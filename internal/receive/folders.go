package receive

import (
	"strings"
	"sync"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
)

// Arrival is a file, or a folder with everything in it.
type Arrival struct {
	From devices.Device
	Name string
	// Files is the number of files of a folder that arrived.
	Files  int
	Folder bool
}

// quietAfter ends a folder when its sender does not say that it is complete:
// it was interrupted, or it has an older birdcp.
const quietAfter = 2 * time.Minute

// folders follows the folders that are arriving, to announce each one once.
type folders struct {
	announce func(Arrival)
	quiet    time.Duration

	mu   sync.Mutex
	open map[string]*openFolder
}

type openFolder struct {
	Arrival
	active int
	timer  *time.Timer
}

func newFolders(announce func(Arrival)) *folders {
	return &folders{announce: announce, quiet: quietAfter, open: map[string]*openFolder{}}
}

// top is the folder of the inbox that holds a path, if it is in one.
func top(path string) (string, bool) {
	name, _, inside := strings.Cut(path, "/")
	return name, inside
}

// start notes that something of a folder is arriving. The returned function
// ends it, and stored says whether it was a file that arrived.
func (f *folders) start(from devices.Device, name string) (end func(stored bool)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.open[name]
	if o == nil {
		o = &openFolder{From: from, Name: name, Folder: true}
		o.timer = time.AfterFunc(f.quiet, func() { f.finish(from, name, true) })
		f.open[name] = o
	}
	o.active++
	return func(stored bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		o.active--
		if stored {
			o.Files++
		}
		o.timer.Reset(f.quiet)
	}
}

// finish announces a folder. A quiet one is left open while a file arrives.
func (f *folders) finish(from devices.Device, name string, quiet bool) {
	f.mu.Lock()
	o := f.open[name]
	if o == nil || o.From.Name != from.Name || quiet && o.active > 0 {
		f.mu.Unlock()
		return
	}
	o.timer.Stop()
	delete(f.open, name)
	f.mu.Unlock()
	if f.announce != nil {
		f.announce(o.Arrival)
	}
}
