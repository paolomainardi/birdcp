package inbox

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func open(t *testing.T) (*Inbox, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "inbox")
	in, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close() })
	return in, dir
}

func save(in *Inbox, name, body string) (string, error) {
	sum := sha256.Sum256([]byte(body))
	return in.Save(name, strings.NewReader(body), int64(len(body)), sum[:])
}

func TestSaveNeverOverwrites(t *testing.T) {
	in, dir := open(t)
	for i, want := range []string{"a.txt", "a (1).txt", "a (2).txt"} {
		got, err := save(in, "a.txt", strings.Repeat("x", i))
		if err != nil || got != want {
			t.Fatalf("Save #%d = %q, %v, want %q", i, got, err, want)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil || len(data) != 0 {
		t.Fatalf("first file changed: %q, %v", data, err)
	}
}

func TestSaveInParallel(t *testing.T) {
	in, dir := open(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := save(in, "same.bin", "data"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 20 {
		t.Fatalf("%d files, %v, want 20", len(entries), err)
	}
}

func TestSaveRejectsUnsafeNames(t *testing.T) {
	in, _ := open(t)
	for _, name := range []string{
		"", ".", "..", "../x", "/etc/passwd", `a\b`, "a\nb", "a\x00", "\xff",
		"txt.\u202egpj", partialPrefix + "x", strings.Repeat("a", 256),
	} {
		if _, err := save(in, name, "x"); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: err = %v", name, err)
		}
	}
}

func TestSaveLeavesNothingAfterAFailure(t *testing.T) {
	in, dir := open(t)
	sum := sha256.Sum256([]byte("hello"))
	if _, err := in.Save("a", strings.NewReader("hullo"), 5, sum[:]); !errors.Is(err, ErrChecksum) {
		t.Errorf("checksum: %v", err)
	}
	if _, err := in.Save("a", strings.NewReader("hell"), 5, sum[:]); !errors.Is(err, ErrSize) {
		t.Errorf("short: %v", err)
	}
	if _, err := in.Save("a", strings.NewReader("hello!"), 5, sum[:]); !errors.Is(err, ErrSize) {
		t.Errorf("long: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("left behind: %v", entries)
	}
}

func TestOpenRemovesOnlyAbandonedTransfers(t *testing.T) {
	dir := t.TempDir()
	id := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	old := time.Now().Add(-2 * time.Hour)
	for name, at := range map[string]time.Time{
		partialPrefix + id:                           old,
		partialPrefix + id[1:] + "2":                 time.Now(), // still being written
		partialPrefix + "backup":                     old,        // not ours
		partialPrefix + "my-very-important-backup-1": old,
		"notes" + partialPrefix + id:                 old,
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	in, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if entries, _ := os.ReadDir(dir); len(entries) != 4 {
		t.Fatalf("left: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(dir, partialPrefix+id)); err == nil {
		t.Fatal("the abandoned transfer is still there")
	}
}

func TestNumbered(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"photo.jpg", "photo (1).jpg"},
		{".env", ".env (1)"},
		{"README", "README (1)"},
	} {
		if got := numbered(tc.name, 1); got != tc.want {
			t.Errorf("numbered(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := numbered(strings.Repeat("è", 127)+"a", 1); len(got) > maxNameBytes {
		t.Errorf("too long: %d", len(got))
	}
}

func TestFolders(t *testing.T) {
	in, dir := open(t)
	for _, want := range []string{"trip", "trip (1)"} {
		if got, err := in.Mkdir("trip"); err != nil || got != want {
			t.Fatalf("Mkdir = %q, %v, want %q", got, err, want)
		}
	}
	if _, err := in.Mkdir("trip (1)/day 1"); err != nil {
		t.Fatal(err)
	}
	if got, err := save(in, "trip (1)/day 1/a.txt", "x"); err != nil || got != "trip (1)/day 1/a.txt" {
		t.Fatalf("Save = %q, %v", got, err)
	}
	for _, name := range []string{"trip/../../x", "/trip", "trip/", "trip//x", "../x"} {
		if _, err := in.Mkdir(name); !errors.Is(err, ErrBadName) {
			t.Errorf("Mkdir(%q) = %v", name, err)
		}
		if _, err := save(in, name, "x"); !errors.Is(err, ErrBadName) {
			t.Errorf("Save(%q) = %v", name, err)
		}
	}
	// A link that leaves the inbox is not followed.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := save(in, "link/x", "x"); err == nil {
		t.Error("wrote through a link")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("outside the inbox: %v", entries)
	}
}
