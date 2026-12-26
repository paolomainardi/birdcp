package syncing

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"syscall"
	"time"
)

// SetPaused stops a folder for a while, or lets it go on. An empty id means
// all the folders there are now.
func (s *Store) SetPaused(ctx context.Context, id string, paused bool) error {
	want := map[string]bool{}
	err := s.Update(func(st *State) error {
		for i := range st.Folders {
			if f := &st.Folders[i]; id == "" || f.ID == id {
				f.Paused, want[f.ID] = paused, true
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.taken(ctx, func(a *api) (bool, error) {
		var folders []folderXML
		err := a.get(ctx, "/rest/config/folders", nil, &folders)
		return !slices.ContainsFunc(folders, func(f folderXML) bool { return want[f.ID] && f.Paused != paused }), err
	})
}

// SetLimit sets how many bytes per second sync sends at most, and receives at
// most. 0 means no limit.
func (s *Store) SetLimit(ctx context.Context, limit int64) error {
	err := s.Update(func(st *State) error {
		st.Limit = limit
		return nil
	})
	if err != nil {
		return err
	}
	return s.taken(ctx, func(a *api) (bool, error) {
		var now limits
		err := a.get(ctx, "/rest/config/options", nil, &now)
		return now == limitsFor(limit), err
	})
}

// taken waits until the service has done what the state says. One from before
// an update of birdcp ignores what it does not know, and the user has to hear
// about it.
func (s *Store) taken(ctx context.Context, done func(*api) (bool, error)) error {
	ok, err := s.noticed(ctx, done)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil && !ok {
		err = errors.New("saved, but the background service does not know it yet, it can be an older version: run `birdcp service install`")
	}
	return err
}

// noticed waits a short time until done says that Syncthing knows a change. It
// is also true when Syncthing does not run.
func (s *Store) noticed(ctx context.Context, done func(*api) (bool, error)) (bool, error) {
	st, err := s.Load()
	if err != nil {
		return false, err
	}
	api := s.api(st.Identity.APIKey)
	defer api.http.CloseIdleConnections()
	for end := time.Now().Add(stopNoticed); ; {
		ok, err := done(api)
		if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, fs.ErrNotExist) {
			return true, nil
		}
		if ctx.Err() != nil || time.Now().After(end) {
			return false, nil
		}
		if err == nil && ok {
			return true, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// paused returns the folders that are paused. One that still syncs, because the
// service has not followed yet, is not among them.
func (a *api) paused(ctx context.Context, st State) map[string]bool {
	out := map[string]bool{}
	for _, f := range st.Folders {
		if f.Paused {
			out[f.ID] = true
		}
	}
	if len(out) == 0 {
		return out
	}
	var running []folderXML
	_ = a.get(ctx, "/rest/config/folders", nil, &running) // without it, nothing syncs
	for _, f := range running {
		if !f.Paused {
			delete(out, f.ID)
		}
	}
	return out
}

// limits are the options of Syncthing that can change while it runs. Its unit
// is 1024 bytes per second, and 0 means no limit.
type limits struct {
	Send int `xml:"maxSendKbps" json:"maxSendKbps"`
	Recv int `xml:"maxRecvKbps" json:"maxRecvKbps"`
	// LAN is needed because the NetBird network can count as a local one, which
	// has no limit otherwise.
	LAN bool `xml:"limitBandwidthInLan" json:"limitBandwidthInLan"`
}

func limitsFor(bytes int64) limits {
	n := int(bytes / 1024)
	return limits{Send: n, Recv: n, LAN: true}
}
