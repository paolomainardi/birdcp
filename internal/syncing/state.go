// Package syncing keeps folders the same on the user's devices. Syncthing does
// the work: birdcp decides what it shares, with whom, and runs it.
package syncing

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
	"github.com/paolomainardi/birdcp/internal/inbox"
)

// Peer is another of the user's devices, and its Syncthing.
type Peer struct {
	Device      string `json:"device"`
	SyncthingID string `json:"syncthingId"`
}

// Folder is a folder this device keeps in sync.
type Folder struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Peers []Peer `json:"peers"`
	// Mode is empty for a folder that syncs both ways.
	Mode Mode `json:"mode,omitzero"`
	// Paused stops the sync until the user resumes it.
	Paused bool `json:"paused,omitzero"`
}

// Name is how the user knows the folder.
func (f Folder) Name() string { return filepath.Base(f.Path) }

// Request is a folder another device wants to sync, waiting for the user.
type Request struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Dir is where the folder is on the other device, below the home directory.
	Dir   string `json:"dir,omitempty"`
	Files int    `json:"files"`
	Size  int64  `json:"size"`
	// OneWay means the other device only sends.
	OneWay bool      `json:"oneWay,omitzero"`
	From   Peer      `json:"from"`
	At     time.Time `json:"at"`
}

func (r Request) is(id, device string) bool { return r.ID == id && r.From.Device == device }

// State is everything birdcp remembers about sync. The configuration of
// Syncthing is always written from it, never read back.
type State struct {
	Folders  []Folder  `json:"folders"`
	Requests []Request `json:"requests"`
	Identity Identity  `json:"identity,omitzero"`
	// Limit is how many bytes per second sync sends at most, and receives at
	// most. 0 means no limit.
	Limit int64 `json:"limit,omitzero"`
}

// Identity is what `syncthing generate` made for birdcp's own Syncthing.
type Identity struct {
	SyncthingID   string `json:"syncthingId"`
	APIKey        string `json:"apiKey"`
	ConfigVersion int    `json:"configVersion"`
}

// Folder returns the folder with an ID.
func (s *State) Folder(id string) (*Folder, bool) {
	i := slices.IndexFunc(s.Folders, func(f Folder) bool { return f.ID == id })
	if i < 0 {
		return nil, false
	}
	return &s.Folders[i], true
}

// SetPeer adds a device to the folder, or updates the one that is there.
func (f *Folder) SetPeer(p Peer) {
	if i := f.peer(p.Device); i >= 0 {
		f.Peers[i] = p
		return
	}
	f.Peers = append(f.Peers, p)
}

// Has reports whether the folder is shared with a device.
func (f *Folder) Has(device string) bool { return f.peer(device) >= 0 }

func (f *Folder) peer(device string) int {
	return slices.IndexFunc(f.Peers, func(p Peer) bool { return p.Device == device })
}

// Store keeps the state on disk. The service and the commands share it.
type Store struct{ dir string }

// DefaultStore is next to the device list.
func DefaultStore() (*Store, error) {
	path, err := devices.DefaultPath()
	if err != nil {
		return nil, err
	}
	return &Store{filepath.Dir(path)}, nil
}

func (s *Store) path() string { return filepath.Join(s.dir, "sync.json") }

// home is the directory of birdcp's own Syncthing.
func (s *Store) home() string { return filepath.Join(s.dir, "syncthing") }

// Load reads the state. A device that never synced has an empty one.
func (s *Store) Load() (State, error) {
	var st State
	data, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, fmt.Errorf("%s is damaged: %w", s.path(), err)
	}
	return st, nil
}

// Update changes the state while no other birdcp can. An error from change
// leaves it as it was.
func (s *Store) Update(change func(*State) error) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(s.dir, "sync.lock"), syscall.LOCK_EX)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := s.Load()
	if err != nil {
		return err
	}
	if err := change(&st); err != nil {
		return err
	}
	data, err := json.Marshal(st, json.Deterministic(true))
	if err != nil {
		return err
	}
	return devices.WriteFile(s.path(), data)
}

// lock takes a lock that ends with the process at the latest.
func lock(path string, how int) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), how)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

var (
	syncthingID = regexp.MustCompile(`^[A-Z2-7]{7}(-[A-Z2-7]{7}){7}$`)
	folderID    = regexp.MustCompile(`^[a-z0-9]{8,64}$`)
)

// ErrInvalid means a request that no birdcp sends.
var ErrInvalid = errors.New("the request is not valid")

// check refuses a request that no birdcp sends. It comes from another device.
func (r Request) check() error {
	switch {
	case !folderID.MatchString(r.ID), !syncthingID.MatchString(r.From.SyncthingID):
		return ErrInvalid
	case !validName(r.Name), len(r.Dir) > 4096, r.Files < 0, r.Size < 0:
		return ErrInvalid
	}
	return nil
}

// validName is the rule for received files, without hidden ones.
func validName(name string) bool {
	return inbox.CheckName(name) == nil && !strings.HasPrefix(name, ".")
}

// Target is where a request lands when the user names no folder: at the same
// place as on the other device, below the home directory.
func (r Request) Target(home string) string {
	parts := strings.Split(r.Dir, "/")
	if r.Dir == "" || slices.ContainsFunc(parts, func(p string) bool { return !validName(p) }) {
		return filepath.Join(home, r.Name)
	}
	return filepath.Join(home, filepath.FromSlash(r.Dir))
}

// BelowHome is what Dir holds: the path from the home directory, or "" when
// the folder is elsewhere.
func BelowHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if home, err = realPath(home); err != nil {
		return ""
	}
	rel, err := filepath.Rel(home, path)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}
