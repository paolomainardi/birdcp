package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"syscall"

	"github.com/paolomainardi/birdcp/internal/inbox"
	"github.com/paolomainardi/birdcp/internal/ui"
)

// pipedInput stands for the output of the command before the pipe. A file with
// this name is "./-".
const pipedInput = "-"

// splitPiped reads the devices after "-", written as "device:name". The name
// is needed once, because every device gets the same file.
func splitPiped(args []string) (names []string, file string, err error) {
	if args[0] != pipedInput {
		return nil, "", errOnlyInput
	}
	for _, arg := range args[1:] {
		device, name, colon := strings.Cut(arg, ":")
		switch {
		case arg == pipedInput, !colon && exists(arg):
			return nil, "", errOnlyInput
		case exists(arg): // "*" can add it, and it must not become a device
			return nil, "", fmt.Errorf("%q is also a file in this folder: run it again from another folder to use the device", arg)
		case !colon:
			return nil, "", fmt.Errorf("the device needs a \":\" and a file name: run `<command> | birdcp - %s:<name>`", ui.Clean(arg))
		case device == "":
			return nil, "", fmt.Errorf("the device name is missing before %q: run `birdcp devices` to list them", arg)
		case name != "" && inbox.CheckName(name) != nil:
			better := path.Base(name)
			if inbox.CheckName(better) != nil {
				better = "<name>"
			}
			return nil, "", fmt.Errorf("%q is not a plain file name, and the other device chooses the folder: run `<command> | birdcp - %s:%s`", name, ui.Clean(device), better)
		case name != "" && file != "" && name != file:
			return nil, "", fmt.Errorf("every device gets the same file, so it cannot be both %q and %q: run `birdcp` once for each name", file, name)
		}
		if name != "" {
			file = name
		}
		names = append(names, device)
	}
	switch {
	case len(names) == 0:
		return nil, "", errors.New("the device is missing: run `<command> | birdcp - <device>:<name>`")
	case file == "":
		return nil, "", fmt.Errorf("the file needs a name on the other device: run `<command> | birdcp - %s:<name>`", ui.Clean(names[0]))
	}
	return names, file, nil
}

var errOnlyInput = errors.New("\"-\" is the output of a command, and is sent alone: run `<command> | birdcp - <device>:<name>`")

// readInput keeps the input in a private file, because the other device needs
// its size and checksum first. The file has no name from the start, so nothing
// stays behind, however birdcp ends.
func readInput(ctx context.Context, input io.Reader, progress func(done int64)) (*os.File, error) {
	f, err := os.CreateTemp("", "birdcp-*")
	if err != nil {
		return nil, err
	}
	if err := os.Remove(f.Name()); err != nil {
		f.Close()
		return nil, err
	}
	var size int64
	copied := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.MultiWriter(f, writerFunc(func(p []byte) (int, error) {
			size += int64(len(p))
			if ctx.Err() == nil {
				progress(size)
			}
			return len(p), ctx.Err()
		})), input)
		copied <- err
	}()
	select {
	case err = <-copied:
	case <-ctx.Done(): // the command before the pipe can stay silent forever
	}
	switch {
	case ctx.Err() != nil:
		err = errors.New("stopped, nothing was sent")
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		err = fmt.Errorf("%s has no room for the output, and nothing was sent: run it again with TMPDIR set to a folder on a larger disk", os.TempDir())
	case err != nil:
		err = fmt.Errorf("cannot read the output of the command, and nothing was sent: %w", err)
	case size == 0:
		err = errors.New("the command before the pipe wrote nothing, so nothing was sent")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

type writerFunc func([]byte) (int, error)

func (w writerFunc) Write(p []byte) (int, error) { return w(p) }

// readPiped reads the input and shows how much arrived.
func readPiped(ctx context.Context, input io.Reader, name string, u *ui.UI) (*os.File, error) {
	bar := u.Bar(ui.Clean(name))
	defer bar.Clear()
	return readInput(ctx, input, func(done int64) { bar.Update("Reading", done, -1) })
}
