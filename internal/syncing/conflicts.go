package syncing

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/paolomainardi/birdcp/internal/inbox"
)

// Copy is one version of a file that two devices changed.
type Copy struct {
	File  string    `json:"file"`
	Saved time.Time `json:"saved"`
	Size  int64     `json:"size"`
	// name is the path below the folder.
	name string
	info fs.FileInfo
}

// IsDir reports whether a folder has taken the name of the file.
func (c Copy) IsDir() bool { return c.info.IsDir() }

// Conflict is a file that two devices changed. Syncthing keeps one version in
// use, and the others next to it.
type Conflict struct {
	Folder Folder
	// Name is the path of the file below the folder, with "/".
	Name string
	// Current is the version in use. It is nil when the file was deleted.
	Current *Copy
	// Others are the versions that are not in use, the newest first.
	Others []Copy
}

// Path is the file in use.
func (c Conflict) Path() string { return filepath.Join(c.Folder.Path, filepath.FromSlash(c.Name)) }

// conflictCopy is how Syncthing names a version that is not in use:
// "notes.txt" becomes "notes.sync-conflict-20261226-101500-ABCDEFG.txt".
var conflictCopy = regexp.MustCompile(`(?s)^(.*)\.sync-conflict-\d{8}-\d{6}-(?:[A-Z2-7]{7})?(\.[^.]*)?$`)

// ConflictOf returns the file that a conflict copy belongs to.
func ConflictOf(name string) (string, bool) {
	dir, base := path.Split(name)
	m := conflictCopy.FindStringSubmatch(base)
	if m == nil {
		return "", false
	}
	file := m[1] + m[2]
	// Another device can make a copy of any name. These belong to Syncthing: its
	// settings, and downloads that are not complete.
	own := strings.ToLower(file) // a Mac does not tell them apart
	if own == "" || own == ".stignore" || strings.HasPrefix(own, ".syncthing.") || strings.HasPrefix(own, "~syncthing~") {
		return "", false
	}
	return dir + file, true
}

// walkConflicts finds the conflict copies below a folder. It reads names only,
// so it is quick: the database of Syncthing would list every file. It goes on
// after a folder that cannot be read, and returns the first such error.
func walkConflicts(ctx context.Context, f Folder, found func(file, name string)) error {
	var unread error
	err := filepath.WalkDir(f.Path, func(at string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			if at == f.Path {
				return err
			}
			if unread == nil {
				unread = err
			}
			return nil
		case at == filepath.Join(f.Path, marker), at == filepath.Join(f.Path, versions):
			return fs.SkipDir
		case !d.Type().IsRegular():
			return nil
		}
		if _, ok := ConflictOf(d.Name()); !ok {
			return nil
		}
		rel, err := filepath.Rel(f.Path, at)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		file, _ := ConflictOf(name)
		found(file, name)
		return nil
	})
	return cmp.Or(err, unread)
}

// CountConflicts counts the files with a conflict. When ctx ends first, it
// returns the ones it found and an error.
func CountConflicts(ctx context.Context, f Folder) (int, error) {
	files := map[string]bool{}
	err := walkConflicts(ctx, f, func(file, _ string) { files[file] = true })
	return len(files), err
}

// Conflicts lists the files of a folder with a conflict, by name. With an
// error, the list can still have some.
func Conflicts(ctx context.Context, f Folder) ([]Conflict, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	copies := map[string][]string{}
	err := walkConflicts(ctx, f, func(file, name string) { copies[file] = append(copies[file], name) })
	out := make([]Conflict, 0, len(copies))
	for file, names := range copies {
		if c := newConflict(f, file, names); len(c.Others) > 0 {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b Conflict) int { return strings.Compare(a.Name, b.Name) })
	return out, err
}

// ConflictAt returns the conflict of one file. With the name of a conflict
// copy, it has only that one, and more is how many others the file has.
func ConflictAt(f Folder, name string) (c Conflict, more int, err error) {
	if !ValidPath(name) {
		return Conflict{}, 0, nil
	}
	file, isCopy := ConflictOf(name)
	if !isCopy {
		file = name
	}
	dir := path.Dir(file)
	entries, err := os.ReadDir(filepath.Join(f.Path, filepath.FromSlash(dir)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Conflict{}, 0, err
	}
	var names []string
	for _, e := range entries {
		at := path.Join(dir, e.Name())
		if of, ok := ConflictOf(at); ok && of == file && e.Type().IsRegular() {
			names = append(names, at)
		}
	}
	if isCopy {
		all := len(names)
		names = slices.DeleteFunc(names, func(n string) bool { return n != name })
		more = all - len(names)
	}
	return newConflict(f, file, names), more, nil
}

func newConflict(f Folder, file string, names []string) Conflict {
	c := Conflict{Folder: f, Name: file, Current: newCopy(f, file)}
	for _, name := range names {
		if other := newCopy(f, name); other != nil {
			c.Others = append(c.Others, *other)
		}
	}
	slices.SortFunc(c.Others, func(a, b Copy) int { return b.Saved.Compare(a.Saved) })
	return c
}

func newCopy(f Folder, name string) *Copy {
	file := filepath.Join(f.Path, filepath.FromSlash(name))
	info, err := os.Lstat(file)
	if err != nil {
		return nil
	}
	return &Copy{File: file, Saved: info.ModTime(), Size: info.Size(), name: name, info: info}
}

// Undo is a version that was not kept, and how to get it back.
type Undo struct{ File, Version string }

// KeepOne ends a conflict with one version: Others[i], or the one in use when
// i is negative. The versions it does not keep become old versions, because
// Syncthing keeps only what another device deletes.
func (s *Store) KeepOne(ctx context.Context, c Conflict, i int) (undo []Undo, err error) {
	root, err := c.open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	changed := []string{c.Name}
	defer func() { s.lookNow(ctx, c.Folder, changed) }()
	drop := func(name string) (archived, error) {
		old, err := archive(root, name)
		if err == nil && old.path != "" {
			changed = append(changed, name)
			undo = append(undo, Undo{File: filepath.Join(c.Folder.Path, filepath.FromSlash(name)), Version: old.id})
		}
		return old, err
	}
	if i >= 0 {
		// It passes through the old versions, so a stop halfway loses nothing.
		chosen, err := archive(root, c.Others[i].name)
		if err != nil {
			return nil, err
		}
		changed = append(changed, c.Others[i].name)
		before, err := drop(c.Name)
		if err != nil {
			return nil, chosen.undo(root, c.Others[i].name, err)
		}
		if err := takeOut(root, chosen.path, c.Name); err != nil {
			err = before.undo(root, c.Name, err)
			return nil, chosen.undo(root, c.Others[i].name, err)
		}
		before.differ(root, c.Name)
	}
	for j, o := range c.Others {
		if j != i {
			if _, err := drop(o.name); err != nil {
				return undo, err
			}
		}
	}
	return undo, nil
}

// KeepAll ends a conflict with every version, each under a free name.
func (s *Store) KeepAll(ctx context.Context, c Conflict) (files []string, err error) {
	root, err := c.open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var changed []string
	defer func() { s.lookNow(ctx, c.Folder, changed) }()
	for _, o := range c.Others {
		moved, err := archive(root, o.name)
		if err != nil {
			return files, err
		}
		if moved.path == "" {
			continue
		}
		name, err := inbox.FirstFree(c.Name, func(free string) error { return takeOut(root, moved.path, free) })
		if err != nil {
			return files, moved.undo(root, o.name, err)
		}
		changed = append(changed, o.name, name)
		files = append(files, filepath.Join(c.Folder.Path, filepath.FromSlash(name)))
	}
	return files, nil
}

// open checks that every version is still the one the user saw.
func (c Conflict) open() (*os.Root, error) {
	if err := c.Folder.check(); err != nil {
		return nil, err
	}
	now := newCopy(c.Folder, c.Name)
	same := (now == nil) == (c.Current == nil) && (now == nil || now.is(*c.Current))
	for _, o := range c.Others {
		now := newCopy(c.Folder, o.name)
		same = same && now != nil && now.is(o)
	}
	if !same {
		return nil, fmt.Errorf("%s changed in the meantime, and nothing was done: run `birdcp sync resolve %s` again", c.Name, Quote(c.Path()))
	}
	return os.OpenRoot(c.Folder.Path)
}

func (c Copy) is(o Copy) bool {
	return os.SameFile(c.info, o.info) && c.Size == o.Size && c.Saved.Equal(o.Saved)
}

// lookNow tells Syncthing about changed files, when it runs.
func (s *Store) lookNow(ctx context.Context, f Folder, names []string) {
	if st, err := s.Load(); err == nil && len(names) > 0 {
		api := s.api(st.Identity.APIKey)
		defer api.http.CloseIdleConnections()
		s.look(ctx, api, f, names...)
	}
}
