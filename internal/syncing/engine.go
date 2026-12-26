package syncing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
)

// MissingError means a device has no Syncthing that birdcp can use.
type MissingError struct {
	// Device is empty for this one.
	Device string
	// Install is what the user does about it on that device.
	Install string
}

func (e *MissingError) Error() string {
	if e.Device == "" {
		return "this device needs Syncthing to sync folders: " + e.Install
	}
	return e.Device + " needs Syncthing to sync folders: on " + e.Device + ", " + e.Install
}

const oldestMajor = 2

// Installed returns the Syncthing command, or a MissingError.
func Installed(ctx context.Context) (string, error) {
	path, err := exec.LookPath("syncthing")
	if err != nil {
		return "", &MissingError{Install: howToInstall()}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := command(ctx, path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("syncthing does not start: %w", err)
	}
	// syncthing v2.2.0 "Hafnium Hornet" (go1.27.4 linux-amd64) ...
	_, version, _ := strings.Cut(string(out), " v")
	major, _, _ := strings.Cut(version, ".")
	if n, err := strconv.Atoi(major); err != nil || n < oldestMajor {
		return "", &MissingError{Install: "update Syncthing to version 2 or later"}
	}
	return path, nil
}

func howToInstall() string {
	for _, m := range []struct{ tool, install string }{
		{"brew", "brew install syncthing"},
		{"pacman", "sudo pacman -S syncthing"},
	} {
		if _, err := exec.LookPath(m.tool); err == nil {
			return "run `" + m.install + "`"
		}
	}
	// The packages of Debian and Ubuntu can be older than version 2.
	return "see https://syncthing.net/downloads"
}

// command runs Syncthing without the settings of the user's own one.
func command(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "ST") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	return cmd
}

// Prepare checks that this device can sync and returns its Syncthing ID,
// which it makes the first time.
func (s *Store) Prepare(ctx context.Context) (string, error) {
	path, err := Installed(ctx)
	if err != nil {
		return "", err
	}
	st, err := s.Load()
	if err != nil || st.Identity.SyncthingID != "" {
		return st.Identity.SyncthingID, err
	}
	err = s.Update(func(now *State) error {
		if now.Identity.SyncthingID == "" {
			if now.Identity, err = s.generate(ctx, path); err != nil {
				return err
			}
		}
		st = *now
		return nil
	})
	return st.Identity.SyncthingID, err
}

func (s *Store) generate(ctx context.Context, path string) (Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if out, err := command(ctx, path, "generate", "--home="+s.home(), "--no-port-probing").CombinedOutput(); err != nil {
		return Identity{}, fmt.Errorf("syncthing generate: %w: %s", err, bytes.TrimSpace(out))
	}
	id, err := command(ctx, path, "device-id", "--home="+s.home()).Output()
	if err != nil {
		return Identity{}, fmt.Errorf("syncthing device-id: %w", err)
	}
	data, err := os.ReadFile(s.config())
	if err != nil {
		return Identity{}, err
	}
	// The version tells Syncthing how to read what birdcp writes.
	var made struct {
		Version int `xml:"version,attr"`
	}
	if err := xml.Unmarshal(data, &made); err != nil {
		return Identity{}, err
	}
	out := Identity{SyncthingID: string(bytes.TrimSpace(id)), APIKey: rand.Text(), ConfigVersion: made.Version}
	if !syncthingID.MatchString(out.SyncthingID) || out.ConfigVersion == 0 {
		return Identity{}, errors.New("this version of Syncthing is not supported")
	}
	return out, nil
}

func (s *Store) config() string { return filepath.Join(s.home(), "config.xml") }

// Engine runs Syncthing while there is a folder to sync.
type Engine struct {
	Store *Store
	// Devices returns the list of the user's devices.
	Devices func() ([]devices.Device, error)
	Log     *slog.Logger
	Port    uint16
	// peerPort is another one in tests, where all devices share an address.
	peerPort uint16
}

const (
	lookEvery = time.Second
	// restartAfter keeps a Syncthing that fails from starting all the time.
	restartAfter = 15 * time.Second
	stopWithin   = 15 * time.Second
)

// Run follows the saved state until ctx is done. It listens on addr only.
func (e *Engine) Run(ctx context.Context, addr netip.Addr) {
	unlock, err := e.Store.takeEngine(ctx)
	if err != nil {
		return
	}
	defer unlock()
	var (
		child   *process
		running []byte
		wait    time.Time
		lastErr string
		missing = map[string]bool{}
	)
	stop := func() {
		if child != nil {
			child.stop()
			child, running = nil, nil
		}
	}
	defer stop()
	for tick := time.NewTicker(lookEvery); ; {
		want, err := e.want(addr)
		if err == nil {
			if child != nil && child.ended() {
				e.Log.Warn("sync stopped, starting it again", "reason", child.err)
				child, running, wait = nil, nil, time.Now().Add(restartAfter)
			}
			if !bytes.Equal(want, running) {
				stop()
				if want != nil && time.Now().After(wait) {
					if child, err = e.start(ctx, want); err == nil {
						running = want
						e.Log.Info("syncing folders", "folders", bytes.Count(want, []byte("<folder ")))
					} else {
						wait = time.Now().Add(restartAfter)
					}
				}
			}
		}
		if child != nil {
			e.wake(ctx, missing)
		}
		text := ""
		if err != nil {
			text = err.Error()
		}
		if text != "" && text != lastErr && ctx.Err() == nil {
			e.Log.Warn("folders are not syncing", "reason", text)
		}
		if text != "" || child != nil {
			lastErr = text
		}
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case <-tick.C:
		}
	}
}

// wake tells Syncthing about a folder that came back, for example with its
// disk. On its own it can take minutes to look again.
func (e *Engine) wake(ctx context.Context, missing map[string]bool) {
	st, err := e.Store.Load()
	if err != nil {
		return
	}
	for _, f := range st.Folders {
		_, err := os.Stat(filepath.Join(f.Path, marker))
		if err == nil && missing[f.ID] {
			api := e.Store.api(st.Identity.APIKey)
			err = api.do(ctx, http.MethodPost, "/rest/db/scan", url.Values{"folder": {f.ID}}, nil)
			api.http.CloseIdleConnections()
		}
		missing[f.ID] = err != nil
	}
}

// want is the configuration Syncthing should have, or nil for no Syncthing.
func (e *Engine) want(addr netip.Addr) ([]byte, error) {
	st, err := e.Store.Load()
	if err != nil || len(st.Folders) == 0 {
		return nil, err
	}
	list, err := e.Devices()
	if err != nil {
		return nil, err
	}
	peerPort := e.peerPort
	if peerPort == 0 {
		peerPort = e.Port
	}
	data, ok, err := e.Store.render(st, list, netip.AddrPortFrom(addr, e.Port), peerPort)
	if !ok {
		return nil, err
	}
	return data, err
}

func (e *Engine) start(ctx context.Context, config []byte) (*process, error) {
	path, err := Installed(ctx)
	if err != nil {
		return nil, err
	}
	if err := writeFile(e.Store.config(), config); err != nil {
		return nil, err
	}
	cmd := command(context.WithoutCancel(ctx), path, "serve", "--home="+e.Store.home(),
		"--no-browser", "--no-upgrade", "--no-restart",
		"--log-file="+filepath.Join(e.Store.home(), "syncthing.log"), "--log-max-size=1000000", "--log-max-old-files=1")
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &process{cmd: cmd, done: make(chan struct{})}
	go func() {
		p.err = cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

type process struct {
	cmd  *exec.Cmd
	done chan struct{}
	// err is set when done is closed.
	err error
}

func (p *process) ended() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *process) stop() {
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(stopWithin):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

func (s *Store) engineLock() string { return filepath.Join(s.dir, "sync-engine.lock") }

// takeEngine waits until no other engine runs: a restarted service can start
// before the old one ended.
func (s *Store) takeEngine(ctx context.Context) (func(), error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	for {
		unlock, err := lock(s.engineLock(), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(lookEvery):
		}
	}
}

// ErrNoService means that nothing on this device keeps the folders in sync.
var ErrNoService = errors.New("birdcp does not run in the background on this device, or an older version does: run `birdcp service install`")

// CheckService returns ErrNoService when no engine runs.
func (s *Store) CheckService() error {
	unlock, err := lock(s.engineLock(), syscall.LOCK_SH|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil
	}
	if err == nil {
		unlock()
	}
	return ErrNoService
}

// FreeSpace is how many bytes fit on the disk of dir, which may not exist yet.
func FreeSpace(dir string) (int64, error) {
	for {
		var st syscall.Statfs_t
		err := syscall.Statfs(dir, &st)
		if err == nil {
			return int64(st.Bavail) * int64(st.Bsize), nil //nolint:gosec,unconvert // the types differ between systems
		}
		if parent := filepath.Dir(dir); errors.Is(err, syscall.ENOENT) && parent != dir {
			dir = parent
			continue
		}
		return 0, err
	}
}
