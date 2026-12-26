package syncing

import (
	"context"
	"errors"
	"net/url"
	"os"
)

// Mode is the direction a folder syncs in, seen from this device.
type Mode string

const (
	// TwoWay is also what an empty mode means.
	TwoWay Mode = "two-way"
	// SendOnly means nothing the other devices do changes the folder here.
	SendOnly Mode = "send-only"
	// ReceiveOnly means changes made here stay here.
	ReceiveOnly Mode = "receive-only"
)

// folderType is what Syncthing calls a mode.
func (m Mode) folderType() string {
	switch m {
	case SendOnly:
		return "sendonly"
	case ReceiveOnly:
		return "receiveonly"
	}
	return "sendreceive"
}

// Mode is the mode the folder gets on this device.
func (r Request) Mode() Mode {
	if r.OneWay {
		return ReceiveOnly
	}
	return TwoWay
}

// ErrMode means that a folder is here already, in another direction.
var ErrMode = errors.New("the folder already syncs in another direction")

// ShareOneWay is Share for a folder that this device only sends.
func (s *Store) ShareOneWay(id, path string, p Peer) error { return s.share(id, path, p, SendOnly) }

// knowsOneWay is in the lock file of an engine that can run one-way folders. An
// older one leaves the file empty, and would sync them both ways.
const knowsOneWay = "one-way"

// CheckOneWay is CheckService for a one-way folder.
func (s *Store) CheckOneWay() error {
	if err := s.CheckService(); err != nil {
		return err
	}
	if data, err := os.ReadFile(s.engineLock()); err != nil || string(data) != knowsOneWay {
		return errors.New("the background service is from an older birdcp, which cannot sync one way: run `birdcp service install`")
	}
	return nil
}

// changedHere is the part of a status of Syncthing about changes made on a
// device that only receives the folder.
type changedHere struct {
	Files   int `json:"receiveOnlyChangedFiles"`
	Links   int `json:"receiveOnlyChangedSymlinks"`
	Deletes int `json:"receiveOnlyChangedDeletes"`
}

func (c changedHere) count() int { return c.Files + c.Links + c.Deletes }

// AnswerFor says where a folder stands for the device that asks.
func (s *Store) AnswerFor(ctx context.Context, device, id string) (Answer, error) {
	out := Answer{OneWay: true}
	var err error
	if out.State, err = s.StateFor(device, id); err != nil || out.State != Accepted {
		return out, err
	}
	st, err := s.Load()
	if err != nil {
		return out, err
	}
	f, ok := st.Folder(id)
	if !ok || f.Mode != ReceiveOnly || !f.Has(device) {
		return out, nil
	}
	api := s.api(st.Identity.APIKey)
	defer api.http.CloseIdleConnections()
	var here struct {
		NeedItems int              `json:"needTotalItems"`
		Sequence  map[string]int64 `json:"remoteSequence"`
		changedHere
	}
	// It fails while Syncthing starts. Then the folder is not up to date yet.
	if api.get(ctx, "/rest/db/status", url.Values{"folder": {id}}, &here) == nil && here.NeedItems == 0 {
		out.Received = here.Sequence[f.Peers[f.peer(device)].SyncthingID]
		out.Changed = here.count()
	}
	return out, nil
}
