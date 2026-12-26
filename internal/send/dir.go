package send

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"
)

// SentDir describes a delivered directory.
type SentDir struct {
	Sent
	Files int
	// Skipped are links and other special files, which are not sent.
	Skipped int
}

// Problem is told about each file that could not be sent.
type Problem func(name string, err error)

// Dir sends a directory with everything in it. A file that fails is reported
// and does not stop the others.
func (c *Client) Dir(ctx context.Context, dir string, progress Progress, problem Problem) (SentDir, error) {
	var sent SentDir
	// WalkDir does not enter a link, so walk the folder it points to. The path
	// is resolved as it is: cleaning "link/../x" first would change its meaning.
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return sent, reason(err)
	}
	// Files are opened inside this root, so one that is replaced by a link
	// during the copy cannot lead out of the folder.
	tree, err := os.OpenRoot(root)
	if err != nil {
		return sent, reason(err)
	}
	defer tree.Close()
	type item struct {
		rel string
		dir bool
	}
	var items []item
	var total int64
	err = fs.WalkDir(tree.FS(), ".", func(rel string, e fs.DirEntry, err error) error {
		switch {
		case err != nil && rel == ".":
			return err
		case err != nil:
			problem(rel, reason(err))
			return nil
		case rel == ".":
		case e.IsDir():
			items = append(items, item{rel, true})
		case e.Type().IsRegular():
			if info, err := e.Info(); err == nil {
				total += info.Size()
			}
			items = append(items, item{rel, false})
		default:
			sent.Skipped++
		}
		return ctx.Err()
	})
	if err != nil {
		return sent, reason(err)
	}

	reply, err := c.mkdir(ctx, DirName(dir))
	if err != nil {
		return sent, err
	}
	sent.Name, sent.Dir = reply.Name, reply.Dir
	// Folders first, in order, then the files, several at once.
	files := make(chan string)
	var mu sync.Mutex // guards sent, moved, progress and problem
	var moved int64
	var wg sync.WaitGroup
	for range parallel {
		wg.Go(func() {
			for rel := range files {
				var last int64
				file, err := c.putFrom(ctx, tree, rel, path.Join(reply.Name, rel), func(stage string, done, _ int64) {
					if stage != "Sending" {
						return
					}
					mu.Lock()
					defer mu.Unlock()
					moved += done - last
					last = done
					if progress != nil {
						progress(stage, min(moved, total), total)
					}
				})
				mu.Lock()
				if err == nil {
					sent.Files++
					sent.Size += file.Size
					sent.Resumed += file.Resumed
				} else if ctx.Err() == nil {
					problem(rel, err)
				}
				mu.Unlock()
			}
		})
	}
	for _, it := range items {
		if !it.dir || ctx.Err() != nil {
			continue
		}
		if _, err := c.mkdir(ctx, path.Join(reply.Name, it.rel)); err != nil && ctx.Err() == nil {
			mu.Lock()
			problem(it.rel, err)
			mu.Unlock()
		}
	}
	for _, it := range items {
		if it.dir || ctx.Err() != nil {
			continue
		}
		files <- it.rel
	}
	close(files)
	wg.Wait()
	if ctx.Err() != nil {
		return sent, ctx.Err()
	}
	c.complete(ctx, reply.Name)
	return sent, nil
}

// putFrom sends a file of a folder, which must still be the regular file that
// was listed.
func (c *Client) putFrom(ctx context.Context, tree *os.Root, rel, target string, progress Progress) (Sent, error) {
	errChanged := errors.New("changed during the copy")
	listed, err := tree.Lstat(rel)
	if err != nil {
		return Sent{}, reason(err)
	}
	if !listed.Mode().IsRegular() {
		return Sent{}, errChanged
	}
	f, err := tree.OpenFile(rel, openFlags, 0)
	if err != nil {
		return Sent{}, reason(err)
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(listed, opened) {
		return Sent{}, errChanged
	}
	return c.put(ctx, f, target, progress)
}

// DirName is the name a folder gets on the other device. A path such as "."
// has no name of its own, so it takes the name of the folder it leads to.
func DirName(dir string) string {
	name := filepath.Base(dir)
	if name != "." && name != ".." {
		return name
	}
	if target, err := filepath.EvalSymlinks(dir); err == nil {
		if abs, err := filepath.Abs(target); err == nil {
			return filepath.Base(abs)
		}
	}
	return name
}

// reason drops the path from an error: the caller already shows it.
func reason(err error) error {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err
	}
	return err
}
