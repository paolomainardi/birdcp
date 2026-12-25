// Package inbox stores received files in one directory.
//
// Every file operation goes through os.Root, so a file can never be written
// outside the inbox, and an existing file is never overwritten.
package inbox

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Errors a sender can cause.
var (
	ErrBadName  = errors.New("invalid file name")
	ErrChecksum = errors.New("the received file does not match its checksum")
	ErrSize     = errors.New("the received file does not match its announced size")
)

const (
	partialPrefix = ".birdcp-partial-"
	maxNameBytes  = 255
	maxCopies     = 10_000
)

// Inbox is a directory that receives files.
type Inbox struct {
	root *os.Root
}

// DefaultDir is ~/Downloads/birdcp.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads", "birdcp"), nil
}

// Open creates the directory if needed and removes unfinished transfers left
// by an earlier run.
func Open(dir string) (*Inbox, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		root.Close()
		return nil, err
	}
	for _, e := range entries {
		if abandoned(e) {
			_ = root.Remove(e.Name())
		}
	}
	return &Inbox{root: root}, nil
}

// abandoned recognizes a file that Save left behind. A recent one can belong
// to another receiver that is still writing it.
func abandoned(e fs.DirEntry) bool {
	id, ok := strings.CutPrefix(e.Name(), partialPrefix)
	notInID := func(r rune) bool { return !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", r) }
	if !ok || len(id) != len(rand.Text()) || strings.ContainsFunc(id, notInID) || !e.Type().IsRegular() {
		return false
	}
	info, err := e.Info()
	return err == nil && time.Since(info.ModTime()) > time.Hour
}

// Close releases the directory.
func (in *Inbox) Close() error { return in.root.Close() }

// checkPath accepts names joined by "/", each of them safe.
func checkPath(name string) error {
	for part := range strings.SplitSeq(name, "/") {
		if err := CheckName(part); err != nil {
			return err
		}
	}
	return nil
}

// Mkdir creates a directory and returns its name. A top-level name that is
// taken gets a number; a directory inside another is created as it is.
func (in *Inbox) Mkdir(name string) (string, error) {
	if err := checkPath(name); err != nil {
		return "", err
	}
	if strings.Contains(name, "/") {
		return name, in.root.MkdirAll(name, 0o700)
	}
	return firstFree(name, func(candidate string) error { return in.root.Mkdir(candidate, 0o700) })
}

// CheckName reports whether a name sent by a peer is a plain, safe file name.
func CheckName(name string) error {
	switch {
	case name == "", name == ".", name == "..",
		len(name) > maxNameBytes,
		!utf8.ValidString(name),
		strings.ContainsAny(name, `/\`),
		strings.HasPrefix(name, partialPrefix),
		strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }):
		return ErrBadName
	}
	return nil
}

// Save writes size bytes from r under name, which can be a path inside a
// directory made by Mkdir, and returns the name used. When
// name is taken, a number is added: "photo.jpg" becomes "photo (1).jpg". The
// file appears under its final name only after its checksum is verified.
func (in *Inbox) Save(name string, r io.Reader, size int64, sum []byte) (string, error) {
	if err := checkPath(name); err != nil {
		return "", err
	}
	partial := partialPrefix + rand.Text()
	f, err := in.root.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	defer in.root.Remove(partial)

	h := sha256.New()
	// One extra byte is enough to notice a body longer than announced.
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, size+1))
	if err == nil {
		err = f.Sync()
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	if n != size {
		return "", ErrSize
	}
	if !bytes.Equal(h.Sum(nil), sum) {
		return "", ErrChecksum
	}
	return in.publish(partial, name)
}

// publish gives the finished file its final name. A hard link fails when the
// name exists, which makes "never overwrite" safe with parallel transfers.
func (in *Inbox) publish(partial, name string) (string, error) {
	return firstFree(name, func(candidate string) error { return in.root.Link(partial, candidate) })
}

// firstFree calls create with name, then with numbered names, until one is
// not taken.
func firstFree(name string, create func(string) error) (string, error) {
	dir, base := path.Split(name)
	for i := range maxCopies {
		candidate := dir + numbered(base, i)
		err := create(candidate)
		if err == nil {
			return candidate, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", fmt.Errorf("too many files named %q", name)
}

func numbered(name string, i int) string {
	if i == 0 {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" { // a dot file such as ".env"
		stem, ext = name, ""
	}
	suffix := fmt.Sprintf(" (%d)", i) + ext
	for len(stem)+len(suffix) > maxNameBytes && stem != "" {
		_, w := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-w]
	}
	return stem + suffix
}
