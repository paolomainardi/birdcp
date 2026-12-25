package main

import (
	"context"
	"log/slog"
	"strings"

	"github.com/paolomainardi/birddrop/internal/ui"
)

// prettyHandler shows the receiver's log to a person at a terminal. The
// background service writes the standard text format instead.
type prettyHandler struct{ u *ui.UI }

func (prettyHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelInfo }

func (h prettyHandler) Handle(_ context.Context, r slog.Record) error {
	attrs := map[string]slog.Value{}
	r.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.Resolve()
		return true
	})
	switch r.Message {
	case "received a file":
		h.u.OK(ui.Clean(attrs["file"].String()) + h.u.Dim("  "+ui.Size(attrs["bytes"].Int64())+"  from "+attrs["from"].String()))
		return nil
	case "ready to receive":
		h.u.Line(h.u.Accent("↓"), " Files land in ", h.u.Bold(attrs["inbox"].String()), h.u.Dim("  Ctrl+C to stop"))
		return nil
	}
	words := []string{r.Message}
	for _, key := range []string{"from", "address", "file"} {
		if v, ok := attrs[key]; ok {
			words = append(words, ui.Clean(v.String()))
		}
	}
	text := strings.Join(words, " ")
	if r.Level >= slog.LevelError {
		h.u.Fail(text)
	} else {
		h.u.Warn(text)
	}
	for _, key := range []string{"reason", "error"} {
		if v, ok := attrs[key]; ok {
			h.u.Hint(v.String())
		}
	}
	return nil
}

func (h prettyHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h prettyHandler) WithGroup(string) slog.Handler      { return h }
