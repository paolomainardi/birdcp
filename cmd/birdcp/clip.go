package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/paolomainardi/birdcp/internal/clipboard"
	"github.com/paolomainardi/birdcp/internal/history"
	"github.com/paolomainardi/birdcp/internal/notify"
	"github.com/paolomainardi/birdcp/internal/receive"
	"github.com/paolomainardi/birdcp/internal/syncing"
	"github.com/paolomainardi/birdcp/internal/ui"
)

func clipFileFlag(fs *flag.FlagSet) *string {
	return fs.String("file", "", "send this PNG image or text `file`")
}

func runClip(ctx context.Context, args []string, stdin *os.File, stdout, stderr io.Writer) error {
	fs := newFlags("clip", stderr)
	port, file := portFlag(fs), clipFileFlag(fs)
	args, err := parseMixed(fs, args)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		fs.Usage()
		return errUsage
	}
	out, errOut := ui.New(stdout), ui.New(stderr)
	text, device, err := splitClip(args, *file)
	// An empty variable in a script must not send the clipboard instead.
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "file" && *file == "" && err == nil {
			err = errors.New("the name after -file is empty, so nothing was sent")
		}
	})
	if err == nil && slices.Equal(text, []string{pipedInput}) && ui.IsTerminal(stdin) {
		err = fmt.Errorf("there is no output to read: run `<command> | birdcp clip - %s:`", ui.Clean(device))
	}
	if err != nil {
		printError(errOut, err)
		return errUsage
	}
	snap, st, err := state(ctx)
	if err != nil {
		return err
	}
	d, err := findDevice(snap, device)
	if err != nil {
		return err
	}
	client, err := newClient(snap, st, d, *port)
	if err != nil {
		return err
	}
	content, err := clipContent(ctx, text, *file, stdin)
	if err != nil {
		return err
	}
	stop := func() {}
	if errOut.Live {
		stop = errOut.Spin("Sending")
	}
	reply, err := client.Clipboard(ctx, content)
	stop()
	if err != nil {
		return err
	}
	defer announceUpdate(ctx, stdout, stderr)
	what := map[string]string{"text": "Text", "image": "Image"}[content.Kind()]
	size := out.Dim("    " + ui.Size(int64(len(content.Data))))
	if reply.Copied {
		out.OK(what + " is on the clipboard of " + out.Bold(d.Name) + size)
		return nil
	}
	out.Warn(what + " saved as a file on " + out.Bold(d.Name) + ": " + ui.Clean(reply.Reason) + size)
	out.Line(out.Dim("In "), ui.Clean(reply.Dir+"/"+reply.Name))
	if clipboard.IsInstall(reply.Install) {
		out.Hint("on " + d.Name + ", run `" + reply.Install + "`")
	}
	return nil
}

// splitClip separates the device from the user's own text, which has one item
// or none.
func splitClip(args []string, file string) (text []string, device string, err error) {
	last := len(args) - 1
	device, ok := strings.CutSuffix(args[last], ":")
	switch {
	case !ok:
		return nil, "", errors.New("the last word must be the device, with a \":\" at the end: run `birdcp clip -h` for examples")
	case device == "":
		return nil, "", errors.New("the device name is missing before \":\": run `birdcp devices` to list them")
	case last > 0 && strings.HasSuffix(args[last-1], ":") && !strings.Contains(args[last-1], " "):
		return nil, "", errors.New("the clipboard goes to one device at a time: run `birdcp clip` once for each")
	case last > 0 && file != "":
		return nil, "", fmt.Errorf("send a text or a file, not both: run `birdcp clip -file <file> %s:`", ui.Clean(device))
	case last > 1:
		return nil, "", fmt.Errorf("a text with spaces needs quotes: run `birdcp clip %s %s:`", syncing.Quote(ui.Clean(strings.Join(args[:last], " "))), ui.Clean(device))
	}
	return args[:last], device, nil
}

// clipContent reads what to send: a file, the user's own text, the output of
// a command, or this clipboard.
func clipContent(ctx context.Context, text []string, file string, stdin io.Reader) (clipboard.Content, error) {
	switch {
	case file != "":
		f, err := os.Open(file)
		if err != nil {
			return clipboard.Content{}, err
		}
		defer f.Close()
		return clipFrom(ctx, f, fmt.Sprintf("%q", file))
	case len(text) > 0 && text[0] == pipedInput:
		return clipFrom(ctx, stdin, "the output of the command")
	case len(text) > 0:
		return clipFrom(ctx, strings.NewReader(text[0]), "the text")
	}
	content, err := clipboard.Read(ctx)
	if errors.Is(err, clipboard.ErrNoSession) {
		return content, errors.New("this device has no desktop session, so it has no clipboard: run `birdcp clip \"<text>\" <device>:` to send a text")
	}
	return content, err
}

// clipFrom stops with ctx: a command before the pipe can stay silent forever.
func clipFrom(ctx context.Context, from io.Reader, name string) (clipboard.Content, error) {
	type result struct {
		data []byte
		err  error
	}
	read := make(chan result, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(from, clipboard.MaxSize+1))
		read <- result{data, err}
	}()
	var r result
	select {
	case r = <-read:
	case <-ctx.Done():
		return clipboard.Content{}, ctx.Err()
	}
	if r.err != nil {
		return clipboard.Content{}, fmt.Errorf("cannot read %s: %w", name, r.err)
	}
	content := clipboard.New(r.data)
	switch err := content.Check(); {
	case errors.Is(err, clipboard.ErrEmpty):
		return content, fmt.Errorf("%s is empty, so nothing was sent", name)
	case errors.Is(err, clipboard.ErrLarge):
		return content, fmt.Errorf("%s has more than %d MB, too much for a clipboard: run `birdcp <file> <device>:` to send a file", name, clipboard.MaxSize>>20)
	case err != nil:
		return content, fmt.Errorf("%s is not text and not a PNG image: run `birdcp <file> <device>:` to send it as a file", name)
	}
	return content, nil
}

// clipboardNote never shows the content: other people can see the screen.
func clipboardNote(a receive.Arrival, dir string) notify.Note {
	n := notify.Note{Title: "Clipboard from " + a.From.Name, Message: "The " + a.Clipboard + " is ready to paste"}
	if a.Name != "" {
		n.Message, n.Path = "Saved as "+a.Name, arrivalPath(a, dir)
	}
	return n
}

// clipboardEntry has no path when the content went on the clipboard.
func clipboardEntry(e history.Entry, a receive.Arrival) history.Entry {
	e.Kind = history.Clipboard
	if a.Name == "" {
		e.Name, e.Path = a.Clipboard, ""
	}
	return e
}
