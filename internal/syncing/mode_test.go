package syncing

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOneWay(t *testing.T) {
	p := newPair(t)
	if err := p.a.CheckOneWay(); err != nil {
		t.Fatal(err)
	}
	folder(t, "a", "notes")
	folder(t, "b", "notes")
	for _, file := range []string{"changed", "deleted", "later", "gone"} {
		p.write("a", file, "original")
	}
	p.write("b", "later", "older") // it is there before the sync, and must stay
	p.share("0123456789ab", true)
	kept := func(file, text string) func() bool {
		return func() bool {
			copies, _ := filepath.Glob(p.path("b", file+".sync-conflict-*"))
			for _, c := range copies {
				if data, _ := os.ReadFile(c); string(data) == text {
					return true
				}
			}
			return false
		}
	}
	waitFor(t, "first sync", func() bool { return p.reads("b", "later", "original") && p.reads("b", "gone", "original") })
	p.waitInSync()
	if !kept("later", "older")() {
		t.Fatal("a file that was there is lost")
	}
	before := p.status(p.b).Changed

	p.write("b", "changed", "mine")
	p.write("b", "later", "mine too")
	p.write("b", "gone", "mine as well")
	p.write("b", "added", "new")
	if err := os.Remove(p.path("b", "deleted")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "changes there", func() bool { return p.status(p.b).Changed == before+5 && p.status(p.a).Changed == before+5 })
	if a, b := p.status(p.a), p.status(p.b); a.State != InSync || b.State != InSync || a.Mode != SendOnly || b.Mode != ReceiveOnly {
		t.Fatalf("%+v\n%+v", a, b)
	}
	if !p.reads("a", "changed", "original") || !p.reads("a", "deleted", "original") {
		t.Fatal("a change came back")
	}
	if _, err := os.Stat(p.path("a", "added")); err == nil {
		t.Fatal("a new file came back")
	}

	// What the sender does next arrives, and the version of the receiver stays.
	p.write("a", "later", "version 2")
	if err := os.Remove(p.path("a", "gone")); err != nil {
		t.Fatal(err)
	}
	if err := p.a.Scan(t.Context(), "0123456789ab"); err != nil {
		t.Fatal(err)
	}
	if got := p.status(p.a); got.State == InSync && !p.reads("b", "later", "version 2") {
		t.Fatalf("in sync too early: %+v", got)
	}
	waitFor(t, "later changes", func() bool {
		_, err := os.Stat(p.path("b", "gone"))
		return p.reads("b", "later", "version 2") && err != nil && kept("later", "mine too")() && kept("gone", "mine as well")()
	})
	if !p.reads("b", "changed", "mine") {
		t.Fatal("another file lost its change")
	}
	p.waitInSync()
}

func TestModesDoNotMix(t *testing.T) {
	s := newStore(t)
	fakeSyncthing(t, "v2.2.0")
	r := request("notes")
	r.OneWay = true
	if answer, _, err := s.Ask(t.Context(), r); err != nil || !answer.OneWay {
		t.Fatalf("%+v, %v", answer, err)
	}
	seen := r
	seen.OneWay = false // the user saw another request
	if _, err := s.Accept(seen, folder(t, "notes"), false); err == nil {
		t.Fatal("a request that changed is accepted")
	}
	f, err := s.Accept(r, folder(t, "notes"), false)
	if err != nil || f.Mode != ReceiveOnly {
		t.Fatalf("%+v, %v", f, err)
	}
	if _, _, err := s.Ask(t.Context(), r); err != nil {
		t.Errorf("asking again: %v", err)
	}
	r.OneWay = false
	if _, _, err := s.Ask(t.Context(), r); !errors.Is(err, ErrMode) {
		t.Errorf("both ways for a one-way folder: %v", err)
	}
	if err := s.Share(r.ID, f.Path, r.From); !errors.Is(err, ErrMode) {
		t.Errorf("share: %v", err)
	}
	if err := s.ShareOneWay("another00000", folder(t, "photos"), r.From); err != nil {
		t.Fatal(err)
	}
	r.ID = "another00000"
	for _, r.OneWay = range []bool{true, false} {
		if _, _, err := s.Ask(t.Context(), r); !errors.Is(err, ErrMode) {
			t.Errorf("a folder that is only sent, one way %v: %v", r.OneWay, err)
		}
	}
}
