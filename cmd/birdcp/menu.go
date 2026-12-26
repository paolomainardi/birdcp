package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
	"github.com/paolomainardi/birdcp/internal/filemenu"
	"github.com/paolomainardi/birdcp/internal/netbird"
	"github.com/paolomainardi/birdcp/internal/notify"
	"github.com/paolomainardi/birdcp/internal/receive"
	"github.com/paolomainardi/birdcp/internal/service"
	"github.com/paolomainardi/birdcp/internal/ui"
)

func menuFlag(fs *flag.FlagSet) *bool {
	return fs.Bool("no-menu", false, "do not add \"Send with birdcp\" to the file manager")
}

// setUpMenu adds or removes the menu entry. Receiving works without it, so a
// problem is only a warning.
func setUpMenu(ctx context.Context, u *ui.UI, off bool) {
	if off {
		if err := filemenu.Uninstall(ctx); err != nil {
			u.Warn("The file manager menu was not removed: " + err.Error())
		}
		return
	}
	exe, err := service.Executable(os.Args[0])
	if err != nil {
		u.Warn("The file manager menu was not added: " + err.Error())
		return
	}
	names, err := filemenu.Install(ctx, exe, os.Getenv("PATH"))
	if err != nil {
		u.Warn("The file manager menu was not added: " + err.Error())
		return
	}
	if len(names) == 0 {
		return
	}
	u.Line(u.Dim("  Menu      "), filemenu.Title, " in ", strings.Join(names, ", "))
	if err := filemenu.CheckDialog(); err != nil {
		u.Warn("The menu cannot ask for a device yet")
		u.Hint(err.Error())
	}
}

// runMenuSend sends the files selected in a file manager. There is no terminal,
// so questions are dialogs and results are notifications. It never fails:
// macOS would show a second message about its own shell script.
func runMenuSend(ctx context.Context, paths []string) {
	if err := menuSend(ctx, paths); err != nil {
		notify.Send(context.WithoutCancel(ctx), notify.Note{Title: "birdcp could not send", Message: strings.ReplaceAll(err.Error(), "`", "")})
	}
}

func menuSend(ctx context.Context, paths []string) error {
	// A file manager passes nothing for files on a network share.
	if len(paths) == 0 {
		return errors.New("select files that are on this device")
	}
	snap, st, err := state(ctx)
	if err != nil {
		return err
	}
	names := readyDevices(ctx, snap, st)
	if len(names) == 0 {
		return errors.New("none of your other devices is ready to receive")
	}
	what := count(len(paths), "item")
	if len(paths) == 1 {
		what = ui.Clean(shownName(paths[0]))
	}
	name, err := filemenu.Choose(ctx, "Send "+count(len(paths), "item")+" to:", names)
	if err != nil || name == "" {
		return err
	}
	client, err := newClient(snap, st, snap.Find(name)[0], receive.DefaultPort)
	if err != nil {
		return err
	}
	// A short copy needs only the notification at the end.
	slow := time.AfterFunc(3*time.Second, func() { notify.Send(ctx, notify.Note{Title: "Sending to " + name, Message: what}) })
	defer slow.Stop()
	var errs []error
	for _, path := range paths {
		problem := func(file string, err error) {
			errs = append(errs, fmt.Errorf("%s: %w", ui.Clean(filepath.Join(shownName(path), file)), err))
		}
		_, _, err := sendOne(ctx, client, path, true, func(string, int64, int64) {}, problem)
		if ctx.Err() != nil {
			return errors.New("stopped: send the files again to continue")
		}
		if err != nil {
			problem("", err)
		}
	}
	switch len(errs) {
	case 0:
	case 1:
		return errs[0]
	default:
		return fmt.Errorf("%w (and %s)", errs[0], count(len(errs)-1, "other problem"))
	}
	slow.Stop()
	notify.Send(ctx, notify.Note{Title: "Sent to " + name, Message: what})
	return nil
}

// readyDevices are the names of the other devices that can receive now.
func readyDevices(ctx context.Context, snap *devices.Snapshot, st *netbird.Status) []string {
	local, err := st.LocalAddr()
	if err != nil {
		return nil
	}
	ready := make([]bool, len(snap.Devices))
	var wg sync.WaitGroup
	for i, d := range snap.Devices {
		if d.IP == local || isPhone(d.OS) || snap.Verify(st, d) != nil {
			continue
		}
		wg.Go(func() {
			ready[i] = probe(ctx, local, netip.AddrPortFrom(d.IP, receive.DefaultPort)) == nil
		})
	}
	wg.Wait()
	var names []string
	for i, d := range snap.Devices {
		if ready[i] {
			names = append(names, d.Name)
		}
	}
	return names
}
