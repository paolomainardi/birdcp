package ui

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestPipedOutputIsPlain(t *testing.T) {
	var out bytes.Buffer
	u := New(&out)
	u.OK("run `birdcp login`")
	b := u.Bar("a.bin")
	b.Update("Sending", 1, 2)
	b.Clear()
	u.Spin("Waiting")()
	if got, want := out.String(), "✓ run `birdcp login`\nWaiting\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTextHighlightsCommands(t *testing.T) {
	u := &UI{color: true}
	if got, want := u.Text("run `birdcp login` there"), "run \x1b[36mbirdcp login\x1b[0m there"; got != want {
		t.Fatalf("got %q", got)
	}
}

func TestSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1000: "1.0 kB", 999_999: "1.0 MB", 524_288_000: "524.3 MB"} {
		if got := Size(n); got != want {
			t.Errorf("Size(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestPad(t *testing.T) {
	if got := Pad("città", 7); got != "città  " {
		t.Errorf("got %q", got)
	}
	got := Pad("a-very-long-holiday-photo-name.jpg", 16)
	if utf8.RuneCountInString(got) != 16 || !strings.HasSuffix(got, ".jpg") {
		t.Errorf("got %q", got)
	}
}

func TestClean(t *testing.T) {
	if got := Clean("a\x1b[31mb"); strings.Contains(got, "\x1b") {
		t.Errorf("got %q", got)
	}
}

func TestBarLine(t *testing.T) {
	b := (&UI{}).Bar("big.bin")
	b.stage = "Sending"
	got := b.line(500, 1000, time.Second)
	if want := "↑ big.bin  ━━━━━━━━━━──────────  50%  500 B/s  2s left"; got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if got, want := b.line(1500, -1, time.Second), "↑ big.bin  Sending  1.5 kB"; got != want {
		t.Fatalf("unknown total: got %q, want %q", got, want)
	}
	if got := b.line(2000, 1000, time.Second); !strings.Contains(got, "100%") {
		t.Fatalf("a growing file: %q", got)
	}
}

func TestSpinStops(t *testing.T) {
	var out bytes.Buffer
	u := &UI{w: &out, Live: true}
	stop := u.Spin("Waiting")
	stop()
	stop()
	if !strings.HasSuffix(out.String(), "\r\x1b[K") {
		t.Fatalf("line not cleared: %q", out.String())
	}
}

func TestNullIsNoTerminal(t *testing.T) {
	f, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if IsTerminal(os.NewFile(f.Fd(), "/dev/stdin")) {
		t.Error("the null device is a terminal")
	}
}

func TestRedrawDoesNotWrap(t *testing.T) {
	var out strings.Builder
	(&UI{w: &out}).redraw("text")
	if got := out.String(); got != "\r\x1b[K\x1b[?7ltext\x1b[?7h" {
		t.Errorf("%q", got)
	}
}
