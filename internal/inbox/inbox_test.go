package inbox

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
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
	return in.Save(File{Name: name, Size: int64(len(body)), Sum: sum[:]}, strings.NewReader(body))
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
		"txt.\u202egpj", partialPrefix + "x", strings.ToUpper(partialPrefix) + "x", strings.Repeat("a", 256),
	} {
		if _, err := save(in, name, "x"); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: err = %v", name, err)
		}
	}
}

func TestSaveLeavesNothingAfterAFailure(t *testing.T) {
	in, dir := open(t)
	sum := sha256.Sum256([]byte("hello"))
	if _, err := in.Save(File{Name: "a", Size: 5, Sum: sum[:]}, strings.NewReader("hullo")); !errors.Is(err, ErrChecksum) {
		t.Errorf("checksum: %v", err)
	}
	if _, err := in.Save(File{Name: "a", Size: 5, Sum: sum[:]}, strings.NewReader("hell")); !errors.Is(err, ErrSize) {
		t.Errorf("short: %v", err)
	}
	if _, err := in.Save(File{Name: "a", Size: 5, Sum: sum[:]}, strings.NewReader("hello!")); !errors.Is(err, ErrSize) {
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
		partialPrefix + strings.Repeat("ab", 32):     old,        // can still be continued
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
	if entries, _ := os.ReadDir(dir); len(entries) != 5 {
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

func TestContinueAnInterruptedFile(t *testing.T) {
	in, dir := open(t)
	body := strings.Repeat("0123456789abcdef", ResumeSize/8)
	digest := sha256.Sum256([]byte(body))
	file := File{Name: "big", Size: int64(len(body)), Sum: digest[:]}
	half := len(body) / 2
	broken := io.MultiReader(strings.NewReader(body[:half]), iotest.ErrReader(errors.New("connection lost")))
	if _, err := in.Save(file, broken); err == nil {
		t.Fatal("want an error")
	}
	if got := in.Offset(digest[:]); got != int64(half) {
		t.Fatalf("Offset = %d, want %d", got, half)
	}
	file.Offset = int64(half) + 1
	if _, err := in.Save(file, strings.NewReader("")); !errors.Is(err, ErrOffset) {
		t.Fatalf("offset after the end: %v", err)
	}
	file.Offset = int64(half)
	if got, err := in.Save(file, strings.NewReader(body[half:])); err != nil || got != "big" {
		t.Fatalf("Save = %q, %v", got, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "big"))
	if err != nil || string(data) != body {
		t.Fatalf("content differs: %d bytes, %v", len(data), err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("left behind: %v", entries)
	}
}

func TestDamagedPartIsNotContinuedTwice(t *testing.T) {
	in, dir := open(t)
	body := strings.Repeat("x", ResumeSize)
	digest := sha256.Sum256([]byte(body))
	if err := os.WriteFile(filepath.Join(dir, resumableName(digest[:])), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := File{Name: "big", Size: int64(len(body)), Sum: digest[:], Offset: 7}
	if _, err := in.Save(file, strings.NewReader(body[7:])); !errors.Is(err, ErrChecksum) {
		t.Fatalf("err = %v", err)
	}
	if got := in.Offset(digest[:]); got != 0 {
		t.Fatalf("Offset = %d", got)
	}
}

func TestSameLargeFileTwiceAtOnce(t *testing.T) {
	in, dir := open(t)
	body := strings.Repeat("y", 2*ResumeSize)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := save(in, "big", body); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err != nil || info.Size() != int64(len(body)) {
			t.Errorf("%s: %v", e.Name(), err)
		}
	}
	if len(entries) != 4 {
		t.Fatalf("%d files", len(entries))
	}
}

// A crash after the final name was given and before the hidden one was removed.
func TestPublishedFileIsNeverWrittenAgain(t *testing.T) {
	in, dir := open(t)
	body := strings.Repeat("z", ResumeSize)
	digest := sha256.Sum256([]byte(body))
	if _, err := save(in, "big", body); err != nil {
		t.Fatal(err)
	}
	hidden := filepath.Join(dir, resumableName(digest[:]))
	if err := os.Link(filepath.Join(dir, "big"), hidden); err != nil {
		t.Fatal(err)
	}
	if got := in.Offset(digest[:]); got != 0 {
		t.Fatalf("Offset = %d", got)
	}
	file := File{Name: "big", Size: int64(len(body)), Sum: digest[:]}
	if _, err := in.Save(file, iotest.ErrReader(errors.New("connection lost"))); err == nil {
		t.Fatal("want an error")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "big")); err != nil || string(data) != body {
		t.Fatalf("the finished file changed: %d bytes, %v", len(data), err)
	}
}

func TestTwoReceiversWithOneInbox(t *testing.T) {
	first, dir := open(t)
	second, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	body := strings.Repeat("w", 2*ResumeSize)
	digest := sha256.Sum256([]byte(body))
	file := File{Name: "big", Size: int64(len(body)), Sum: digest[:]}
	pr, pw := io.Pipe()
	done := make(chan error)
	go func() {
		_, err := first.Save(file, pr)
		done <- err
	}()
	if _, err := io.WriteString(pw, body[:ResumeSize]); err != nil {
		t.Fatal(err)
	}
	busy := file
	busy.Offset = 10
	if _, err := second.Save(busy, strings.NewReader(body[10:])); !errors.Is(err, ErrOffset) {
		t.Fatalf("continued a file in use: %v", err)
	}
	if _, err := second.Save(file, strings.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(pw, body[ResumeSize:]); err != nil {
		t.Fatal(err)
	}
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"big", "big (1)"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != body {
			t.Errorf("%s: %d bytes, %v", name, len(data), err)
		}
	}
}

// Another receiver is between giving the final name and removing the hidden
// one: its file must stay untouched.
func TestFileBeingFinishedElsewhere(t *testing.T) {
	in, dir := open(t)
	body := strings.Repeat("q", ResumeSize)
	digest := sha256.Sum256([]byte(body))
	hidden := resumableName(digest[:])
	owned := in.openResumable(hidden)
	if owned == nil {
		t.Fatal("not opened")
	}
	defer owned.Close()
	if err := os.Link(filepath.Join(dir, hidden), filepath.Join(dir, "first")); err != nil {
		t.Fatal(err)
	}
	if got, err := save(in, "second", body); err != nil || got != "second" {
		t.Fatalf("Save = %q, %v", got, err)
	}
	info, err := os.Stat(filepath.Join(dir, hidden))
	if err != nil || info.Size() != 0 {
		t.Fatalf("the file of the other receiver was touched: %v, %v", info, err)
	}
}

func TestOldPartInUseIsKept(t *testing.T) {
	in, dir := open(t)
	hidden := resumableName(make([]byte, sha256.Size))
	path := filepath.Join(dir, hidden)
	for _, inUse := range []bool{true, false} {
		f := in.openResumable(hidden)
		if f == nil {
			t.Fatal("not opened")
		}
		old := time.Now().Add(-2 * keepResumable)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		if !inUse {
			f.Close()
		}
		other, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		other.Close()
		if _, err := os.Stat(path); (err == nil) != inUse {
			t.Fatalf("in use %v: %v", inUse, err)
		}
		f.Close()
	}
}
