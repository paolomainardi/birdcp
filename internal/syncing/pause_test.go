package syncing

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
)

// pair is two devices on one machine, each with a real Syncthing.
type pair struct {
	t    *testing.T
	a, b *Store
	// root holds the home of each device, a and b.
	root         string
	portA, portB uint16
	stop         func()
}

func newPair(t *testing.T) *pair {
	t.Helper()
	if _, err := exec.LookPath("syncthing"); err != nil {
		if os.Getenv("BIRDCP_TEST_SYNC") != "" {
			t.Fatal(err)
		}
		t.Skip("syncthing is not installed")
	}
	// Short: the path of a socket has a limit of about 100 characters.
	root, err := os.MkdirTemp("/tmp", "bcp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("HOME", root)
	p := &pair{t: t, root: root, portA: freePort(t), portB: freePort(t)}
	p.a, p.b = &Store{filepath.Join(root, "a", "conf")}, &Store{filepath.Join(root, "b", "conf")}
	p.start()
	t.Cleanup(func() { p.stop() })
	return p
}

func (p *pair) start() {
	p.t.Helper()
	lo := netip.MustParseAddr("127.0.0.1")
	list := func() ([]devices.Device, error) {
		return []devices.Device{{Name: "macbook", IP: lo}, {Name: "desktop", IP: lo}}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 2)
	for _, e := range []*Engine{
		{Store: p.a, Devices: list, Log: slog.New(slog.DiscardHandler), Port: p.portA, peerPort: p.portB},
		{Store: p.b, Devices: list, Log: slog.New(slog.DiscardHandler), Port: p.portB, peerPort: p.portA},
	} {
		go func() { e.Run(ctx, lo); done <- struct{}{} }()
	}
	p.stop = func() { cancel(); <-done; <-done }
	waitFor(p.t, "engine", func() bool { return p.a.CheckService() == nil && p.b.CheckService() == nil })
}

// share syncs the folder "notes" of a with b.
func (p *pair) share(id string, oneWay bool) {
	p.t.Helper()
	ctx := p.t.Context()
	own, err := p.a.Prepare(ctx)
	if err != nil {
		p.t.Fatal(err)
	}
	r := Request{ID: id, Name: "notes", Dir: "notes", OneWay: oneWay, From: Peer{"macbook", own}}
	answer, _, err := p.b.Ask(ctx, r)
	if err != nil {
		p.t.Fatal(err)
	}
	share := p.a.Share
	if oneWay {
		share = p.a.ShareOneWay
	}
	if err := share(r.ID, folder(p.t, "a", "notes"), Peer{"desktop", answer.SyncthingID}); err != nil {
		p.t.Fatal(err)
	}
	if _, err := p.b.Accept(r, filepath.Join(p.root, "b", "notes"), true); err != nil {
		p.t.Fatal(err)
	}
}

func (p *pair) status(s *Store) Status {
	p.t.Helper()
	other, me := p.b, "macbook"
	if s == p.b {
		other, me = p.a, "desktop"
	}
	rows, _, err := s.Status(p.t.Context(), func(ctx context.Context, _, id string) (Answer, error) { return other.AnswerFor(ctx, me, id) }, nil)
	if err != nil || len(rows) != 1 {
		p.t.Fatalf("status: %+v, %v", rows, err)
	}
	return rows[0]
}

func (p *pair) waitInSync() {
	p.t.Helper()
	waitFor(p.t, "in sync", func() bool { return p.status(p.a).State == InSync && p.status(p.b).State == InSync })
}

func (p *pair) path(device, file string) string { return filepath.Join(p.root, device, "notes", file) }

func (p *pair) write(device, file, text string) {
	p.t.Helper()
	if err := os.WriteFile(p.path(device, file), []byte(text), 0o600); err != nil {
		p.t.Fatal(err)
	}
}

func (p *pair) reads(device, file, text string) bool {
	data, err := os.ReadFile(p.path(device, file))
	return err == nil && string(data) == text
}

func TestPauseAndLimit(t *testing.T) {
	p := newPair(t)
	const id = "0123456789ab"
	folder(t, "a", "notes")
	p.write("a", "one", "1")
	p.share(id, false)
	p.waitInSync()

	if err := p.a.SetPaused(t.Context(), id, true); err != nil {
		t.Fatal(err)
	}
	p.write("a", "two", "2")
	waitFor(t, "paused on both", func() bool { return p.status(p.a).State == Paused && p.status(p.b).State == PausedThere })
	// The file of the configuration has to say it too, not only the running one.
	p.stop()
	p.start()
	waitFor(t, "paused after a restart", func() bool { return p.status(p.b).State == PausedThere })
	time.Sleep(3 * time.Second)
	if p.reads("b", "two", "2") {
		t.Fatal("it syncs while it is paused")
	}
	if err := p.a.SetPaused(t.Context(), "", false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "resumed", func() bool { return p.reads("b", "two", "2") })
	p.waitInSync()

	st, _ := p.a.Load()
	api := p.a.api(st.Identity.APIKey)
	defer api.http.CloseIdleConnections()
	uptime := func() int {
		var out struct {
			Uptime int `json:"uptime"`
		}
		if err := api.get(t.Context(), "/rest/system/status", nil, &out); err != nil {
			t.Fatal(err)
		}
		return out.Uptime
	}
	before := uptime()
	if err := p.a.SetLimit(t.Context(), 1e6); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	random := make([]byte, 5e6)
	_, _ = rand.Read(random)
	big := string(random)
	p.write("a", "big", big)
	waitFor(t, "a large file", func() bool { return p.reads("b", "big", big) })
	if took := time.Since(start); took < 4*time.Second {
		t.Errorf("5 MB in %s, with a limit of 1 MB per second", took)
	}
	if err := p.a.SetLimit(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if after := uptime(); after < before {
		t.Error("the limit restarted the sync")
	}

	// Stop has to work while it is paused.
	if err := p.a.SetPaused(t.Context(), "", true); err != nil {
		t.Fatal(err)
	}
	if err := p.a.Stop(t.Context(), id, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "stopped", func() bool { return p.status(p.b).State == NotShared })
}
