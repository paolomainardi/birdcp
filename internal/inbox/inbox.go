// Package inbox stores received files in one directory.
//
// Every file operation goes through os.Root, so a file can never be written
// outside the inbox, and an existing file is never overwritten.
package inbox

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// Errors a sender can cause.
var (
	ErrBadName  = errors.New("invalid file name")
	ErrChecksum = errors.New("the received file does not match its checksum")
	ErrSize     = errors.New("the received file does not match its announced size")
	ErrOffset   = errors.New("the interrupted copy cannot continue from there")
)

const (
	partialPrefix = ".birdcp-partial-"
	maxNameBytes  = 255
	maxCopies     = 10_000

	// ResumeSize is the size from which an interrupted file is kept, so that
	// the next copy continues it.
	ResumeSize = 1 << 20

	keepRandom    = time.Hour
	keepResumable = 7 * 24 * time.Hour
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
	in := &Inbox{root: root}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		root.Close()
		return nil, err
	}
	for _, e := range entries {
		if !abandoned(e) {
			continue
		}
		if len(e.Name()) != len(resumableName(make([]byte, sha256.Size))) {
			_ = root.Remove(e.Name())
		} else if f := in.openResumable(e.Name()); f != nil {
			_ = root.Remove(e.Name())
			f.Close()
		}
	}
	return in, nil
}

// abandoned recognizes a file that Save left behind. A recent one can belong
// to another receiver that is still writing it, or can still be continued.
func abandoned(e fs.DirEntry) bool {
	id, ok := strings.CutPrefix(e.Name(), partialPrefix)
	if !ok || !e.Type().IsRegular() {
		return false
	}
	var keep time.Duration
	switch {
	case len(id) == len(rand.Text()) && strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == "":
		keep = keepRandom
	case len(id) == 2*sha256.Size && strings.Trim(id, "0123456789abcdef") == "":
		keep = keepResumable
	default:
		return false
	}
	info, err := e.Info()
	return err == nil && time.Since(info.ModTime()) > keep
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
	return FirstFree(name, func(candidate string) error { return in.root.Mkdir(candidate, 0o700) })
}

// reserved recognizes the names of unfinished files. Case is ignored, because
// it makes no difference on most Macs.
func reserved(name string) bool {
	return len(name) >= len(partialPrefix) && strings.EqualFold(name[:len(partialPrefix)], partialPrefix)
}

// CheckName reports whether a name sent by a peer is a plain, safe file name.
func CheckName(name string) error {
	switch {
	case name == "", name == ".", name == "..",
		len(name) > maxNameBytes,
		!utf8.ValidString(name),
		strings.ContainsAny(name, `/\`),
		reserved(name),
		strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }):
		return ErrBadName
	}
	return nil
}

// Offset is how much of an interrupted file is already here. It is a hint:
// Save checks it again when it owns the file.
func (in *Inbox) Offset(sum []byte) int64 {
	info, err := in.root.Lstat(resumableName(sum))
	if err != nil || !reusable(info) {
		return 0
	}
	return info.Size()
}

// The name is the checksum of the whole file, so only the same content can
// continue it, whatever the file is called.
func resumableName(sum []byte) string { return partialPrefix + hex.EncodeToString(sum) }

// reusable reports that nothing else points to an unfinished file. After a
// crash at the wrong moment it can be the same file as a finished one, which
// must never be written again.
func reusable(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && st.Nlink == 1
}

// openResumable opens the unfinished file of a checksum and locks it until it
// is closed. It returns nil when another transfer owns it, in this receiver
// or in another one with the same inbox. Only the owner may write or remove
// the file, so everything else happens after the lock.
func (in *Inbox) openResumable(name string) *os.File {
	f, err := in.root.OpenFile(name, os.O_RDWR|os.O_CREATE|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return nil
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil
	}
	// The previous owner can have finished it between the open and the lock.
	opened, errOpened := f.Stat()
	named, errNamed := in.root.Lstat(name)
	if errOpened != nil || errNamed != nil || !os.SameFile(opened, named) {
		f.Close()
		return nil
	}
	if !reusable(opened) {
		// Left by a crash after the finished file got its name.
		_ = in.root.Remove(name)
		f.Close()
		return nil
	}
	return f
}

// File is what a sender announces about a file.
type File struct {
	// Name can be a path inside a directory made by Mkdir.
	Name string
	Size int64
	Sum  []byte
	// Offset is how much of the file is skipped, because Offset reported it.
	Offset int64
}

// Save stores a file read from r and returns the name used. When the name is
// taken, a number is added: "photo.jpg" becomes "photo (1).jpg". The file
// appears under its final name only after its checksum is verified.
func (in *Inbox) Save(file File, r io.Reader) (string, error) {
	if err := checkPath(file.Name); err != nil {
		return "", err
	}
	if file.Size < 0 || file.Offset < 0 || file.Offset > file.Size {
		return "", ErrOffset
	}
	var f *os.File
	partial, keep := resumableName(file.Sum), false
	if file.Size >= ResumeSize {
		f = in.openResumable(partial)
		keep = f != nil
	}
	if f == nil {
		if file.Offset > 0 {
			return "", ErrOffset
		}
		partial = partialPrefix + rand.Text()
		var err error
		if f, err = in.root.OpenFile(partial, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600); err != nil {
			return "", err
		}
	}
	// Closing releases the lock, so it comes after everything else.
	defer f.Close()
	complete, err := receive(f, file, r)
	if err != nil {
		// An incomplete file can be continued later. Any other cannot be used.
		if complete || !keep {
			_ = in.root.Remove(partial)
		}
		return "", err
	}
	defer in.root.Remove(partial)
	return in.publish(partial, file.Name)
}

// receive writes the rest of a file after its offset and verifies all of it.
// complete reports that the content is all there, right or wrong.
func receive(f *os.File, file File, r io.Reader) (complete bool, err error) {
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	if info.Size() < file.Offset {
		return false, ErrOffset
	}
	if err := f.Truncate(file.Offset); err != nil {
		return false, err
	}
	h := sha256.New()
	if _, err := io.CopyN(h, f, file.Offset); err != nil {
		return false, err
	}
	want := file.Size - file.Offset
	// One extra byte is enough to notice a body longer than announced.
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, want+1))
	switch {
	case err != nil:
		return false, err
	case n != want:
		return n > want, ErrSize
	case !bytes.Equal(h.Sum(nil), file.Sum):
		return true, ErrChecksum
	}
	return true, f.Sync()
}

// publish gives the finished file its final name. A hard link fails when the
// name exists, which makes "never overwrite" safe with parallel transfers.
func (in *Inbox) publish(partial, name string) (string, error) {
	return FirstFree(name, func(candidate string) error { return in.root.Link(partial, candidate) })
}

// FirstFree calls create with name, then with numbered names, until one is
// not taken.
func FirstFree(name string, create func(string) error) (string, error) {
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
