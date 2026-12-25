package send

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paolomainardi/birddrop/internal/devices"
	"github.com/paolomainardi/birddrop/internal/inbox"
	"github.com/paolomainardi/birddrop/internal/receive"
)

// receiver starts a real receiver on loopback.
func receiver(t *testing.T, allow bool, maxSize int64) (*Client, string) {
	t.Helper()
	dir := t.TempDir()
	in, err := inbox.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close() })
	s := &receive.Server{
		Inbox:   in,
		Dir:     "~/inbox",
		Log:     slog.New(slog.DiscardHandler),
		MaxSize: maxSize,
		Authorize: func(_ context.Context, a netip.Addr) (devices.Device, error) {
			if !allow {
				return devices.Device{}, errors.New("not yours")
			}
			return devices.Device{Name: "laptop", IP: a}, nil
		},
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return New(netip.MustParseAddrPort(srv.Listener.Addr().String())), dir
}

func file(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSendAndReceive(t *testing.T) {
	c, dir := receiver(t, true, 0)
	for _, tc := range []struct{ name, body string }{
		{"notes.txt", "hello"},
		{"empty", ""},
		{"100% città #1?.txt", "odd name"},
		{"big.bin", strings.Repeat("0123456789", 500_000)},
	} {
		sent, err := c.File(t.Context(), file(t, tc.name, tc.body), nil)
		if err != nil || sent.Name != tc.name || sent.Dir != "~/inbox" || sent.Size != int64(len(tc.body)) {
			t.Fatalf("%q: saved as %q, %v", tc.name, sent.Name, err)
		}
		got, err := os.ReadFile(filepath.Join(dir, sent.Name))
		if err != nil || string(got) != tc.body {
			t.Fatalf("%q: content differs (%d bytes), %v", tc.name, len(got), err)
		}
	}
}

func TestRefusedSender(t *testing.T) {
	c, dir := receiver(t, false, 0)
	if _, err := c.File(t.Context(), file(t, "a.txt", "hello"), nil); err == nil || !strings.Contains(err.Error(), "birddrop login") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("stored: %v", entries)
	}
}

func TestFileTooLarge(t *testing.T) {
	c, _ := receiver(t, true, 3)
	if _, err := c.File(t.Context(), file(t, "a.txt", "hello"), nil); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("err = %v", err)
	}
}

func TestDirectoryIsRefused(t *testing.T) {
	c, _ := receiver(t, true, 0)
	if _, err := c.File(t.Context(), t.TempDir(), nil); err == nil {
		t.Fatal("a directory was sent")
	}
}
