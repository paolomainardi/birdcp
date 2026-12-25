package send

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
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
	// "." and ".." have no name of their own.
	abs, err := filepath.Abs(dir)
	if err != nil {
		return sent, err
	}
	// WalkDir does not enter a link, so walk the folder it points to.
	root, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return sent, reason(err)
	}
	type item struct {
		path, rel string
		dir       bool
	}
	var items []item
	var total int64
	err = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		switch {
		case err != nil && p == root:
			return err
		case err != nil:
			problem(rel, reason(err))
			return nil
		case p == root:
		case e.IsDir():
			items = append(items, item{p, rel, true})
		case e.Type().IsRegular():
			if info, err := e.Info(); err == nil {
				total += info.Size()
			}
			items = append(items, item{p, rel, false})
		default:
			sent.Skipped++
		}
		return ctx.Err()
	})
	if err != nil {
		return sent, reason(err)
	}

	reply, err := c.mkdir(ctx, filepath.Base(abs))
	if err != nil {
		return sent, err
	}
	sent.Name, sent.Dir = reply.Name, reply.Dir
	for _, it := range items {
		target := path.Join(reply.Name, it.rel)
		if it.dir {
			_, err = c.mkdir(ctx, target)
		} else {
			var file Sent
			file, err = c.put(ctx, it.path, target, func(stage string, done, _ int64) {
				if stage == "Sending" && progress != nil {
					progress(stage, min(sent.Size+done, total), total)
				}
			})
			if err == nil {
				sent.Files++
				sent.Size += file.Size
			}
		}
		if ctx.Err() != nil {
			return sent, ctx.Err()
		}
		if err != nil {
			problem(it.rel, err)
		}
	}
	return sent, nil
}

// reason drops the path from an error: the caller already shows it.
func reason(err error) error {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err
	}
	return err
}
