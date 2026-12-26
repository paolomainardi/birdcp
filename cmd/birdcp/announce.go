package main

import (
	"context"
	"io"

	"github.com/paolomainardi/birdcp/internal/ui"
	"github.com/paolomainardi/birdcp/internal/update"
)

// announceUpdate adds a line about a newer release, for people only: a script
// or an agent does not get it.
func announceUpdate(ctx context.Context, stdout, stderr io.Writer) {
	u := ui.New(stderr)
	if !u.Live || !ui.New(stdout).Live || ctx.Err() != nil {
		return
	}
	path, err := update.DefaultPath()
	if err != nil {
		return
	}
	release, ok := update.Available(path, buildVersion())
	if !ok {
		return
	}
	u.Line()
	u.Line("birdcp ", u.Bold(release), " is available ", u.Dim("(you have "+buildVersion()+")"))
	u.Hint(update.HowTo(ctx, version == ""))
}
