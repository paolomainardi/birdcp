package syncing

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Phase is what a folder is doing with one device.
type Phase string

const (
	// InSync means both devices have the same files.
	InSync Phase = "in-sync"
	// Syncing means files are moving, in either direction.
	Syncing Phase = "syncing"
	// Asked means the user has not answered on the other device.
	Asked Phase = "waiting"
	// Offline means the other device cannot be reached.
	Offline Phase = "offline"
	// NotShared means the other device declined or stopped the sync.
	NotShared Phase = "not-shared"
	// Starting means the devices know each other and are connecting.
	Starting Phase = "starting"
	// Problem means some files, or the whole folder, cannot sync.
	Problem Phase = "problem"
)

// FileProblem is a file that cannot sync.
type FileProblem struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}

// Status is a folder and one device it syncs with.
type Status struct {
	ID     string `json:"id"`
	Folder string `json:"folder"`
	Device string `json:"device"`
	State  Phase  `json:"state"`
	// Percent is how much both devices have, while syncing.
	Percent int `json:"percent"`
	// Left is how many bytes still have to move.
	Left     int64         `json:"left"`
	Files    int           `json:"files"`
	Size     int64         `json:"size"`
	Problems []FileProblem `json:"problems,omitempty"`
	// Fix is the next step, when the user has to do something.
	Fix string `json:"fix,omitempty"`
}

// AskDevice asks a device where a folder stands there.
type AskDevice func(ctx context.Context, device, id string) (string, error)

// Status looks at every folder with every device it syncs with.
func (s *Store) Status(ctx context.Context, ask AskDevice) ([]Status, error) {
	st, err := s.Load()
	if err != nil {
		return nil, err
	}
	api := s.api(st.Identity.APIKey)
	defer api.http.CloseIdleConnections()
	// The first question can come while Syncthing still starts.
	var conns struct {
		Connections map[string]struct {
			Connected bool `json:"connected"`
		} `json:"connections"`
	}
	_ = api.get(ctx, "/rest/system/connections", nil, &conns)

	var out []Status
	for _, f := range st.Folders {
		for _, p := range f.Peers {
			out = append(out, Status{ID: f.ID, Folder: f.Path, Device: p.Device})
		}
	}
	var wg sync.WaitGroup
	i := 0
	for _, f := range st.Folders {
		for _, p := range f.Peers {
			row := &out[i]
			i++
			connected := conns.Connections[p.SyncthingID].Connected
			wg.Go(func() { api.fill(ctx, row, p, connected, ask) })
		}
	}
	wg.Wait()
	return out, nil
}

func (a *api) fill(ctx context.Context, row *Status, p Peer, connected bool, ask AskDevice) {
	var here struct {
		State       string `json:"state"`
		Error       string `json:"error"`
		GlobalFiles int    `json:"globalFiles"`
		GlobalBytes int64  `json:"globalBytes"`
		NeedBytes   int64  `json:"needBytes"`
		NeedItems   int    `json:"needTotalItems"`
		PullErrors  int    `json:"pullErrors"`
	}
	folder := url.Values{"folder": {row.ID}}
	errHere := a.get(ctx, "/rest/db/status", folder, &here)
	row.Files, row.Size = here.GlobalFiles, here.GlobalBytes

	if here.Error != "" {
		row.State, row.Problems = Problem, []FileProblem{{File: row.Folder, Reason: plainReason(here.Error)}}
		row.Fix = fixFolder(here.Error, row.Folder)
		return
	}
	var there struct {
		RemoteState string `json:"remoteState"`
		NeedBytes   int64  `json:"needBytes"`
		NeedItems   int    `json:"needItems"`
		NeedDeletes int    `json:"needDeletes"`
	}
	errThere := a.get(ctx, "/rest/db/completion", url.Values{"folder": {row.ID}, "device": {p.SyncthingID}}, &there)
	if errHere != nil || errThere != nil || !connected || there.RemoteState != "valid" {
		// Syncthing cannot tell a device that is off from one whose user did
		// not accept. birdcp on the other device can.
		state, err := ask(ctx, p.Device, row.ID)
		switch {
		case err != nil:
			row.State = Offline
		case state == Waiting:
			row.State, row.Fix = Asked, "on "+p.Device+", run `birdcp sync accept`"
		case state == Accepted:
			row.State = Starting
		default:
			row.State, row.Fix = NotShared, "run `birdcp sync stop "+Quote(row.Folder)+"`, or ask again with `birdcp sync "+Quote(row.Folder)+" "+p.Device+":`"
		}
		return
	}
	if here.PullErrors > 0 {
		var list struct {
			Errors []struct{ Path, Error string } `json:"errors"`
		}
		_ = a.get(ctx, "/rest/folder/errors", folder, &list)
		for _, e := range list.Errors {
			row.Problems = append(row.Problems, FileProblem{File: e.Path, Reason: plainReason(e.Error)})
		}
		if len(row.Problems) > 0 {
			row.State = Problem
			return
		}
	}
	row.Left = here.NeedBytes + there.NeedBytes
	if here.NeedItems+there.NeedItems+there.NeedDeletes == 0 && here.State == "idle" {
		row.State, row.Percent = InSync, 100
		return
	}
	row.State = Syncing
	if row.Size > 0 {
		row.Percent = int(max(0, min(99, 100-row.Left*100/row.Size)))
	}
}

// plainReason says Syncthing's most common errors in words that help.
func plainReason(reason string) string {
	switch {
	case strings.Contains(reason, "uses different upper or lowercase"):
		return "another file has the same name in upper or lower case: rename one of them"
	case strings.Contains(reason, "path missing"), strings.Contains(reason, "marker missing"):
		return "the folder is not there, so nothing is synced or deleted"
	case strings.Contains(reason, "no space left"), strings.Contains(reason, "insufficient space"):
		return "the disk is full"
	case strings.Contains(reason, "permission denied"), strings.Contains(reason, "operation not permitted"):
		return "birdcp has no permission to write it"
	}
	return reason
}

func fixFolder(reason, folder string) string {
	switch {
	case strings.Contains(reason, "marker missing"), strings.Contains(reason, "path missing"):
		return "bring it back, or run `birdcp sync stop " + Quote(folder) + "` if you removed it on purpose"
	case strings.Contains(reason, "permission denied"), strings.Contains(reason, "operation not permitted"):
		return "give birdcp access to the folder"
	}
	return ""
}

// Quote writes a path so that it can be pasted in a shell.
func Quote(path string) string {
	const plain = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+:@~"
	if strings.Trim(path, plain) == "" {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// api talks to birdcp's own Syncthing through a socket only the user can open.
type api struct {
	http *http.Client
	key  string
}

func (s *Store) api(key string) *api {
	return &api{key: key, http: &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", s.socket())
		}},
	}}
}

func (a *api) get(ctx context.Context, path string, query url.Values, out any) error {
	return a.do(ctx, http.MethodGet, path, query, out)
}

// do reads the answer into out, unless it is nil.
func (a *api) do(ctx context.Context, method, path string, query url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, "http://syncthing"+path+"?"+query.Encode(), http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", a.key)
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("syncthing answered %s", resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.UnmarshalRead(io.LimitReader(resp.Body, 16<<20), out)
}
