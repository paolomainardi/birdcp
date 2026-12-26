// Package ui draws birdcp's terminal output.
//
// Colors and moving parts appear on a terminal only. Piped output is plain
// text, one line per result. NO_COLOR and TERM=dumb are respected.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// UI writes to one stream.
type UI struct {
	w io.Writer
	// Live is true on a terminal that can redraw a line.
	Live  bool
	color bool
}

// New detects what w can show.
func New(w io.Writer) *UI {
	u := &UI{w: w}
	if f, ok := w.(*os.File); ok && os.Getenv("TERM") != "dumb" {
		u.Live = IsTerminal(f)
	}
	u.color = u.Live && os.Getenv("NO_COLOR") == ""
	return u
}

// IsTerminal reports whether a person is at the other end of f.
func IsTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull) // also a character device
	return err != nil || !os.SameFile(info, null)
}

func (u *UI) paint(code, s string) string {
	if !u.color || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// Bold makes s stand out.
func (u *UI) Bold(s string) string { return u.paint("1", s) }

// Dim makes s recede.
func (u *UI) Dim(s string) string { return u.paint("2", s) }

// Green marks success.
func (u *UI) Green(s string) string { return u.paint("32", s) }

// Yellow marks a warning.
func (u *UI) Yellow(s string) string { return u.paint("33", s) }

// Red marks an error.
func (u *UI) Red(s string) string { return u.paint("31", s) }

// Accent marks commands, links and activity.
func (u *UI) Accent(s string) string { return u.paint("36", s) }

// Text highlights the `commands` in a message.
func (u *UI) Text(s string) string {
	if !u.color {
		return s
	}
	parts := strings.Split(s, "`")
	for i := 1; i < len(parts)-1; i += 2 {
		parts[i] = u.Accent(parts[i])
	}
	return strings.Join(parts, "")
}

// Line prints one line.
func (u *UI) Line(parts ...string) { fmt.Fprintln(u.w, strings.Join(parts, "")) }

// Print writes text without ending the line, for a question.
func (u *UI) Print(s string) { fmt.Fprint(u.w, s) }

// OK prints a success.
func (u *UI) OK(s string) { u.Line(u.Green("✓"), " ", u.Text(s)) }

// Warn prints a problem that does not stop the command.
func (u *UI) Warn(s string) { u.Line(u.Yellow("!"), " ", u.Text(s)) }

// Fail prints an error.
func (u *UI) Fail(s string) { u.Line(u.Red("✗"), " ", u.Text(s)) }

// Hint prints the next step under a message.
func (u *UI) Hint(s string) { u.Line("  ", u.Dim("→"), " ", u.Text(s)) }

// redraw replaces the current line. Line wrap is off while it writes: a line
// that wraps could not be replaced any more.
func (u *UI) redraw(s string) {
	if s != "" {
		s = "\x1b[?7l" + s + "\x1b[?7h"
	}
	fmt.Fprint(u.w, "\r\x1b[K", s)
}

// Clean makes a name from another device safe to print.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, s)
}

// Pad fills s with spaces up to width, and shortens it when it is longer.
func Pad(s string, width int) string {
	n := utf8.RuneCountInString(s)
	if n <= width {
		return s + strings.Repeat(" ", width-n)
	}
	// Keep the end: it holds the extension.
	r := []rune(s)
	tail := (width - 1) / 3
	return string(r[:width-1-tail]) + "…" + string(r[n-tail:])
}

// Size formats a number of bytes.
func Size(n int64) string {
	const units = "kMGTPE"
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	v, i := float64(n)/1000, 0
	for v >= 999.95 && i < len(units)-1 {
		v /= 1000
		i++
	}
	return fmt.Sprintf("%.1f %cB", v, units[i])
}

// Bar is a progress bar that updates in place.
type Bar struct {
	u     *UI
	name  string
	stage string
	first int64 // already done at the start, from an interrupted copy
	start time.Time
	last  time.Time
}

const (
	barWidth  = 20
	drawEvery = 100 * time.Millisecond
)

// Bar starts a progress bar. The name is already padded.
func (u *UI) Bar(name string) *Bar { return &Bar{u: u, name: name} }

// Update redraws the bar. A negative total is not known yet. Quick transfers end before the first draw.
func (b *Bar) Update(stage string, done, total int64) {
	if !b.u.Live || total == 0 {
		return
	}
	now := time.Now()
	if stage != b.stage {
		b.stage, b.first, b.start, b.last = stage, done, now, now
	}
	if now.Sub(b.last) < drawEvery {
		return
	}
	b.last = now
	b.u.redraw(b.line(done, total, now.Sub(b.start)))
}

func (b *Bar) line(done, total int64, elapsed time.Duration) string {
	if total < 0 {
		return fmt.Sprintf("%s %s  %s", b.u.Accent("↑"), b.name, b.u.Dim(b.stage+"  "+Size(done)))
	}
	done = min(done, total) // the file can grow while it is read
	full := int(done * barWidth / total)
	bar := b.u.Accent(strings.Repeat("━", full)) + b.u.Dim(strings.Repeat("─", barWidth-full))
	detail := b.stage
	if speed := int64(float64(done-b.first) / elapsed.Seconds()); b.stage == "Sending" && speed > 0 {
		left := time.Duration((total-done)/speed+1) * time.Second
		detail = Size(speed) + "/s  " + left.String() + " left"
	}
	return fmt.Sprintf("%s %s  %s %3d%%  %s", b.u.Accent("↑"), b.name, bar, done*100/total, b.u.Dim(detail))
}

// Clear removes the bar.
func (b *Bar) Clear() {
	if b.u.Live {
		b.u.redraw("")
	}
}

// Spin shows a spinner next to text until the returned function is called.
func (u *UI) Spin(text string) (stop func()) {
	if !u.Live {
		u.Line(text)
		return func() {}
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
		for i := 0; ; i++ {
			u.redraw(u.Accent(string(frames[i%len(frames)])) + " " + u.Dim(text))
			select {
			case <-done:
				u.redraw("")
				return
			case <-time.After(drawEvery):
			}
		}
	})
	return sync.OnceFunc(func() {
		close(done)
		wg.Wait()
	})
}
