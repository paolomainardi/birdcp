package receive

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
)

func TestFolders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var got []Arrival
		f := newFolders(func(a Arrival) { got = append(got, a) })
		mac := devices.Device{Name: "macbook"}

		f.start(mac, "photos")(false) // the folder itself
		first, second := f.start(mac, "photos"), f.start(mac, "photos")
		first(true)
		second(true)
		f.start(mac, "photos")(false) // a file that failed
		f.finish(devices.Device{Name: "laptop"}, "photos", false)
		if len(got) != 0 {
			t.Fatalf("too early: %+v", got)
		}
		f.finish(mac, "photos", false)
		f.finish(mac, "photos", false)
		time.Sleep(2 * quietAfter)
		synctest.Wait()
		if len(got) != 1 || got[0] != (Arrival{From: mac, Name: "photos", Files: 2, Folder: true}) {
			t.Fatalf("got %+v", got)
		}

		// An older sender never says that it is done.
		got = nil
		f.start(mac, "old")(false)
		end := f.start(mac, "old") // a file that takes longer than the limit
		time.Sleep(2 * quietAfter)
		synctest.Wait()
		if len(got) != 0 {
			t.Fatalf("while a file arrives: %+v", got)
		}
		end(true)
		time.Sleep(quietAfter + time.Second)
		synctest.Wait()
		if len(got) != 1 || got[0].Files != 1 || len(f.open) != 0 {
			t.Fatalf("got %+v, open %v", got, f.open)
		}
	})
}
