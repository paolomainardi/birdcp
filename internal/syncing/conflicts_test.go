package syncing

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConflictOf(t *testing.T) {
	const tag = ".sync-conflict-20261226-101500-ABCDEFG"
	for name, want := range map[string]string{
		"notes" + tag + ".txt": "notes.txt", "a/b" + tag + ".tar": "a/b.tar", "Makefile" + tag: "Makefile", tag + ".env": ".env",
		"a.tar" + tag + ".gz": "a.tar.gz", "a.sync-conflict-20261226-101500-.txt": "a.txt",
		tag + ".stignore": "", tag + ".STIGNORE": "", ".syncthing.Makefile" + tag + ".tmp": "", "sub/~syncthing~a" + tag + ".tmp": "",
		"notes.txt": "", tag: "", "dir" + tag + ".d/notes.txt": "", "a.sync-conflict-1.txt": "", "a" + tag + ".b.c": "",
	} {
		if got, ok := ConflictOf(name); got != want || ok != (want != "") {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

const (
	oldCopy    = ".sync-conflict-20261225-101500-ABCDEFG"
	recentCopy = ".sync-conflict-20261226-101500-ABCDEFG"
)

func conflictAt(t *testing.T, f Folder, name string, others int) Conflict {
	t.Helper()
	c, _, err := ConflictAt(f, name)
	if err != nil || len(c.Others) != others {
		t.Fatalf("%s: %+v, %v", name, c, err)
	}
	return c
}

// bringBack checks that Syncthing finds a version that was not kept.
func bringBack(t *testing.T, s *Store, f Folder, u Undo, text string) {
	t.Helper()
	name, err := filepath.Rel(f.Path, u.File)
	if err != nil {
		t.Fatal(err)
	}
	k := versionsOf(t, s, f, filepath.ToSlash(name))
	if len(k.Versions) == 0 || k.Versions[0].ID != u.Version {
		t.Fatalf("%s: %+v, want %s", name, k.Versions, u.Version)
	}
	if _, err := s.Restore(t.Context(), k, k.Versions[0]); err != nil || read(t, f.Path, name) != text {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestResolveWithSyncthing(t *testing.T) {
	s, f := realFolder(t)
	put(t, f.Path, "sub/a.txt", "mine")
	put(t, f.Path, "sub/a"+oldCopy+".txt", "other")

	undo, err := s.KeepOne(t.Context(), conflictAt(t, f, "sub/a.txt", 1), -1)
	if err != nil || len(undo) != 1 || read(t, f.Path, "sub/a.txt") != "mine" {
		t.Fatalf("keep current: %+v, %v", undo, err)
	}
	bringBack(t, s, f, undo[0], "other")

	undo, err = s.KeepOne(t.Context(), conflictAt(t, f, "sub/a"+oldCopy+".txt", 1), 0)
	if err != nil || len(undo) != 1 || read(t, f.Path, "sub/a.txt") != "other" {
		t.Fatalf("keep other: %+v, %v", undo, err)
	}
	conflictAt(t, f, "sub/a.txt", 0)
	bringBack(t, s, f, undo[0], "mine")

	// One device deleted the file, and there are two copies.
	put(t, f.Path, "b"+oldCopy, "old")
	put(t, f.Path, "b"+recentCopy, "new")
	c := conflictAt(t, f, "b", 2)
	if c.Current != nil {
		t.Fatalf("a deleted file is in use: %+v", c.Current)
	}
	i := 0
	if c.Others[i].File != filepath.Join(f.Path, "b"+oldCopy) {
		i = 1
	}
	if undo, err = s.KeepOne(t.Context(), c, i); err != nil || len(undo) != 1 || read(t, f.Path, "b") != "old" {
		t.Fatalf("two copies: %+v, %v", undo, err)
	}
	bringBack(t, s, f, undo[0], "new")
	files, err := s.KeepAll(t.Context(), conflictAt(t, f, "b", 1))
	if err != nil || len(files) != 1 || read(t, f.Path, "b (1)") != "new" || read(t, f.Path, "b") != "old" {
		t.Fatalf("keep all: %v, %v", files, err)
	}
	if list, err := Conflicts(t.Context(), f); err != nil || len(list) != 0 {
		t.Errorf("left: %+v, %v", list, err)
	}
}

func TestResolveIsCareful(t *testing.T) {
	s := newStore(t)
	f := Folder{ID: "1", Path: folder(t, "notes")}
	folder(t, "notes", marker)
	put(t, f.Path, "a.txt", "mine")
	put(t, f.Path, "a"+oldCopy+".txt", "other")
	c := conflictAt(t, f, "a.txt", 1)
	put(t, f.Path, "a.txt", "mine, changed")
	if _, err := s.KeepOne(t.Context(), c, 0); err == nil || !strings.Contains(err.Error(), "changed in the meantime") {
		t.Errorf("changed: %v", err)
	}
	if _, err := s.KeepAll(t.Context(), c); err == nil {
		t.Error("changed: all kept")
	}
	if read(t, f.Path, "a.txt") != "mine, changed" || read(t, f.Path, "a"+oldCopy+".txt") != "other" {
		t.Error("something moved")
	}

	if err := os.Remove(filepath.Join(f.Path, marker)); err != nil { // another disk
		t.Fatal(err)
	}
	if _, err := s.KeepOne(t.Context(), conflictAt(t, f, "a.txt", 1), 0); err == nil || !strings.Contains(err.Error(), "bring it back") {
		t.Errorf("the folder is away: %v", err)
	}
	folder(t, "notes", marker)

	// A folder has the name: the other version cannot take it, and stays.
	put(t, f.Path, "b.txt/inner", "")
	put(t, f.Path, "b"+oldCopy+".txt", "other")
	if _, err := s.KeepOne(t.Context(), conflictAt(t, f, "b.txt", 1), 0); err == nil || !strings.Contains(err.Error(), "folder now") {
		t.Errorf("a folder: %v", err)
	}
	if read(t, f.Path, "b"+oldCopy+".txt") != "other" {
		t.Error("the other version is gone")
	}
}

func TestCountConflicts(t *testing.T) {
	newStore(t)
	f := Folder{Path: t.TempDir()}
	for _, name := range []string{"a.txt", "a" + oldCopy + ".txt", "a" + recentCopy + ".txt", "sub/b" + oldCopy, "sub/.stversions/d" + oldCopy, ".stversions/c" + oldCopy + "~20261226-101500.txt"} {
		put(t, f.Path, name, "")
	}
	put(t, f.Path, ".stversions/e"+oldCopy, "")
	if c, _, err := ConflictAt(f, ".stversions/e"+oldCopy); err != nil || len(c.Others) != 0 {
		t.Errorf("an old version is a conflict: %+v, %v", c, err)
	}
	if err := os.Symlink("a.txt", filepath.Join(f.Path, "link"+oldCopy)); err != nil {
		t.Fatal(err)
	}
	if n, err := CountConflicts(t.Context(), f); n != 3 || err != nil {
		t.Errorf("%d, %v", n, err)
	}
	if os.Getuid() != 0 {
		folder(t, "notes", marker)
		closed := folder(t, "notes", "closed")
		put(t, filepath.Dir(closed), "a"+oldCopy, "")
		if err := os.Chmod(closed, 0); err != nil {
			t.Fatal(err)
		}
		if list, err := Conflicts(t.Context(), Folder{Path: filepath.Dir(closed)}); !errors.Is(err, os.ErrPermission) || len(list) != 1 {
			t.Errorf("a folder that cannot be read: %+v, %v", list, err)
		}
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := CountConflicts(ended, f); !errors.Is(err, context.Canceled) {
		t.Errorf("no limit: %v", err)
	}
}
