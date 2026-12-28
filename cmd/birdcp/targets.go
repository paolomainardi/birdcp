package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/paolomainardi/birdcp/internal/devices"
	"github.com/paolomainardi/birdcp/internal/netbird"
	"github.com/paolomainardi/birdcp/internal/send"
	"github.com/paolomainardi/birdcp/internal/ui"
)

// allDevices stands for every other device that is ready, unless a device has
// this name.
const allDevices = "all"

// target is a device that gets the files.
type target struct {
	name   string
	addr   netip.Addr
	client *send.Client
	// giveUp stops at the first file when the device cannot be reached, so
	// that the next device does not wait for it.
	giveUp bool
}

// splitTargets separates the files from the devices at the end, which are
// written as "device:". A file with such a name is written as "./name:". It is
// never guessed: "*" can add one that looks like a device.
func splitTargets(args []string) (paths, names []string, err error) {
	paths, names, err = cutTargets(args, isTarget)
	if err != nil {
		return nil, nil, err
	}
	for i, name := range names {
		if exists(name+":") && (i < len(names)-1 || isAll(name)) {
			return nil, nil, fmt.Errorf("\"%s\" can be a device or the file in this folder: run it again with \"./%[1]s\" to send the file, or from another folder to use the device", ui.Clean(name+":"))
		}
	}
	switch {
	case len(names) == 0:
		return nil, nil, noTarget(args)
	case len(paths) == 0:
		return nil, nil, fmt.Errorf("nothing to copy: run `birdcp <file> %s`", strings.Join(args, " "))
	}
	return paths, names, nil
}

// cutTargets cuts the devices off the end of args.
func cutTargets(args []string, isDevice func(string) bool) (rest, names []string, err error) {
	first := len(args)
	for first > 0 && isDevice(args[first-1]) {
		first--
	}
	for _, arg := range args[first:] {
		if arg == ":" {
			return nil, nil, errors.New("the device name is missing before \":\": run `birdcp devices` to list them")
		}
		names = append(names, strings.TrimSuffix(arg, ":"))
	}
	return args[:first], names, nil
}

func isTarget(arg string) bool { return strings.HasSuffix(arg, ":") && !strings.Contains(arg, "/") }

func isAll(name string) bool { return strings.EqualFold(name, allDevices) }

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// noTarget explains what is wrong when the last argument is not a device.
func noTarget(args []string) error {
	last := args[len(args)-1]
	_, statErr := os.Stat(last)
	host, dir, colon := strings.Cut(last, ":")
	switch {
	case len(args) == 1 && statErr != nil:
		return fmt.Errorf("unknown command %q: run `birdcp help`", last)
	case statErr != nil && strings.HasSuffix(last, ":"):
		return fmt.Errorf("%q is not a device: run `birdcp devices` to list them", last)
	case statErr != nil && colon:
		return errRemotePath(host, dir)
	case statErr != nil:
		return fmt.Errorf("the device needs a \":\" at the end: run `birdcp <file> %s:`", last)
	}
	return fmt.Errorf("the device is missing: run `birdcp %s <device>:`", filepath.Base(last))
}

func errRemotePath(host, dir string) error {
	return fmt.Errorf("the other device chooses where files land, so %q cannot be used: run `birdcp <file> %s:`", dir, host)
}

// checkPaths finds a device among the files. Without this, the files would go
// to the devices after it only.
func checkPaths(snap *devices.Snapshot, paths []string) error {
	for _, path := range paths {
		host, dir, colon := strings.Cut(path, ":")
		if !colon || exists(path) {
			continue
		}
		if isTarget(path) {
			return fmt.Errorf("a device comes after the files: run `birdcp <file>... %s <device>:`", ui.Clean(path))
		}
		if isAll(host) || len(snap.Find(host)) > 0 {
			return errRemotePath(host, dir)
		}
	}
	return nil
}

// findTargets checks every device before anything is sent. skipped says which
// devices "all:" left out, and why.
func findTargets(ctx context.Context, snap *devices.Snapshot, st *netbird.Status, names []string, port uint16) (to []target, skipped []string, err error) {
	known := func(d devices.Device) bool {
		return slices.ContainsFunc(to, func(t target) bool { return t.addr == d.IP })
	}
	add := func(d devices.Device) error {
		client, err := newClient(snap, st, d, port)
		if err == nil && !known(d) {
			to = append(to, target{name: d.Name, addr: d.IP, client: client})
		}
		return err
	}
	all := false
	for _, name := range names {
		if isAll(name) && !namedAll(snap.Devices) {
			all = true
			continue
		}
		d, err := findDevice(snap, name)
		if err != nil {
			return nil, nil, err
		}
		if err := add(d); err != nil {
			return nil, nil, err
		}
	}
	if all {
		states, err := deviceStates(ctx, snap, st, port)
		if err != nil {
			return nil, nil, err
		}
		for i, d := range snap.Devices {
			switch {
			case states[i].kind == thisDevice || known(d):
			case states[i].kind != ready:
				skipped = append(skipped, d.Name+": "+states[i].text)
			default:
				if err := add(d); err != nil {
					return nil, nil, err
				}
			}
		}
		if len(to) == 0 {
			return nil, skipped, errors.New("none of your other devices is ready to receive")
		}
	}
	for i := range to {
		to[i].giveUp = len(to) > 1
	}
	return to, skipped, nil
}

func namedAll(list []devices.Device) bool {
	return slices.ContainsFunc(list, func(d devices.Device) bool { return d.Name == allDevices })
}

// sendToEach sends to one device after the other. A device that fails does not
// stop the others.
func sendToEach(ctx context.Context, to []target, files parcel, stdout, stderr io.Writer) error {
	out, errOut := ui.New(stdout), ui.New(stderr)
	if len(to) == 1 {
		return sendAll(ctx, to[0], files, out, errOut)
	}
	failed, err := eachTarget(ctx, to, func(i int, t target) error {
		if i > 0 {
			out.Line()
		}
		return sendAll(ctx, t, files, out, errOut)
	})
	if err != nil {
		return err
	}
	out.Line()
	if len(failed) > 0 {
		errOut.Fail(fmt.Sprintf("%d of %d devices did not get everything: %s", len(failed), len(to), strings.Join(failed, ", ")))
		errOut.Hint("send what is missing again, to " + targetList(failed) + " only")
		return errFailed
	}
	out.OK(fmt.Sprintf("Sent to %d devices", len(to)))
	return nil
}

// eachTarget calls send for one device after the other, and returns the names
// of those that failed.
func eachTarget(ctx context.Context, to []target, send func(int, target) error) (failed []string, err error) {
	for i, t := range to {
		err := send(i, t)
		if ctx.Err() != nil {
			for _, rest := range to[i:] {
				failed = append(failed, rest.name)
			}
			return nil, fmt.Errorf("stopped: run the command again for %s only", targetList(failed))
		}
		if err != nil {
			failed = append(failed, t.name)
		}
	}
	return failed, nil
}

func targetList(names []string) string { return strings.Join(names, ": ") + ":" }

// deviceKind says how a device can be used now.
type deviceKind int

const (
	away deviceKind = iota
	online
	ready
	thisDevice
)

type deviceState struct {
	kind deviceKind
	text string
}

// deviceStates looks at every device of the list at the same time.
func deviceStates(ctx context.Context, snap *devices.Snapshot, st *netbird.Status, port uint16) ([]deviceState, error) {
	local, err := st.LocalAddr()
	if err != nil {
		return nil, err
	}
	states := make([]deviceState, len(snap.Devices))
	var wg sync.WaitGroup
	for i, d := range snap.Devices {
		wg.Go(func() {
			peer, ok := st.Peer(d.IP)
			switch {
			case d.IP == local:
				states[i] = deviceState{thisDevice, "this device"}
			case isPhone(d.OS):
				states[i] = deviceState{away, "phones are not supported yet"}
			case !ok || snap.Verify(st, d) != nil:
				states[i] = deviceState{away, "not reachable"}
			default:
				err := probe(ctx, local, netip.AddrPortFrom(d.IP, port))
				switch {
				case err == nil:
					states[i] = deviceState{ready, "ready"}
				case errors.Is(err, syscall.ECONNREFUSED):
					states[i] = deviceState{online, "online, birdcp is not running"}
				case peer.Connected():
					states[i] = deviceState{online, "online, birdcp does not answer"}
				default:
					states[i] = deviceState{away, "offline"}
				}
			}
		})
	}
	wg.Wait()
	return states, nil
}
