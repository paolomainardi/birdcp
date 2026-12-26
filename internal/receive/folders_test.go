package receive

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
)

func TestFolders(t *testing.T) {
	mac := devices.Device{Name: "macbook"}
	for name, tc := range map[string]struct {
		run  func(t *testing.T, f *folders, got *[]Arrival)
		want int // files, or -1 for no announcement
	}{
		"complete": {func(t *testing.T, f *folders, got *[]Arrival) {
			f.start(mac, "x")(0, 0, true) // the folder itself
			first, second := f.start(mac, "x"), f.start(mac, "x")
			first(1, 10, true)
			second(1, 10, true)
			f.start(mac, "x")(0, 0, false) // a file that failed
			f.finish(devices.Device{Name: "laptop"}, "x")
			if len(*got) != 0 {
				t.Errorf("too early: %+v", *got)
			}
			f.finish(mac, "x")
			f.finish(mac, "x")
		}, 2},
		"complete while a file arrives": {func(t *testing.T, f *folders, got *[]Arrival) {
			end := f.start(mac, "x")
			f.finish(mac, "x")
			if len(*got) != 0 {
				t.Errorf("too early: %+v", *got)
			}
			end(1, 10, true)
		}, 1},
		"older sender": {func(t *testing.T, f *folders, got *[]Arrival) {
			f.start(mac, "x")(0, 0, true)
			time.Sleep(quietAfter - time.Second)
			end := f.start(mac, "x") // takes longer than the limit
			time.Sleep(2 * quietAfter)
			synctest.Wait()
			if len(*got) != 0 {
				t.Errorf("while a file arrives: %+v", *got)
			}
			end(1, 10, true)
		}, 1},
		"everything refused": {func(_ *testing.T, f *folders, _ *[]Arrival) {
			f.start(mac, "x")(0, 0, false)
		}, -1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var got []Arrival
				f := newFolders(func(a Arrival) { got = append(got, a) })
				tc.run(t, f, &got)
				time.Sleep(2 * quietAfter)
				synctest.Wait()
				if tc.want < 0 && len(got) != 0 || tc.want >= 0 && (len(got) != 1 || got[0] != (Arrival{From: mac, Name: "x", Files: tc.want, Folder: true, Size: int64(tc.want) * 10})) {
					t.Errorf("got %+v", got)
				}
				if len(f.open) != 0 {
					t.Errorf("still open: %v", f.open)
				}
			})
		})
	}
}
