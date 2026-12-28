package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paolomainardi/birdcp/internal/clipboard"
)

func TestSplitClip(t *testing.T) {
	for _, tc := range []struct{ args, file, text, devices, problem string }{
		{args: "desktop:", devices: "desktop"},
		{args: "see you at 6|desktop:", text: "see you at 6", devices: "desktop"},
		{args: "at 6:|desktop:", text: "at 6:", devices: "desktop"},
		{args: "-|desktop:", text: "-", devices: "desktop"},
		{args: "desktop:", file: "logo.png", devices: "desktop"},
		{args: "hello", problem: "the last word must be the device"},
		{args: ":", problem: "the device name is missing"},
		{args: "laptop:|desktop:", devices: "laptop desktop"},
		{args: "hello|laptop:|all:", text: "hello", devices: "laptop all"},
		{args: "https://a/b:|desktop:", text: "https://a/b:", devices: "desktop"},
		{args: "hello|:|desktop:", problem: "the device name is missing"},
		{args: "hello|desktop:", file: "logo.png", problem: "not both"},
		{args: "see|you|desktop:", problem: `birdcp clip 'see you' desktop:`},
	} {
		text, names, err := splitClip(strings.Split(tc.args, "|"), tc.file)
		if tc.problem != "" {
			if err == nil || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("%s: err = %v, want %q", tc.args, err, tc.problem)
			}
			continue
		}
		if err != nil || strings.Join(text, "|") != tc.text || strings.Join(names, " ") != tc.devices {
			t.Errorf("%s: got %q, %q, %v", tc.args, text, names, err)
		}
	}
}

func TestClipContent(t *testing.T) {
	dir := t.TempDir()
	png := "\x89PNG\r\n\x1a\nrest"
	for name, data := range map[string]string{"logo.png": png, "a.txt": "from a file", "photo.jpg": "\xff\xd8\xff\xe0", "zero": "a\x00b"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	for _, tc := range []struct{ text, file, stdin, kind, data, problem string }{
		{text: "hello", kind: clipboard.Text, data: "hello"},
		{text: "a.txt", kind: clipboard.Text, data: "a.txt"}, // never the file
		{text: "GIF89a is a text", kind: clipboard.Text, data: "GIF89a is a text"},
		{text: "-", stdin: "piped\n", kind: clipboard.Text, data: "piped\n"},
		{text: "-", stdin: png, kind: clipboard.PNG, data: png},
		{file: "logo.png", kind: clipboard.PNG, data: png},
		{file: "a.txt", kind: clipboard.Text, data: "from a file"},
		{file: "photo.jpg", problem: "does not open"},
		{file: "zero", problem: "is not text and not a PNG, JPG or GIF image"},
		{file: "missing", problem: "no such file"},
		{text: "", problem: "the text is empty"},
		{text: "-", problem: "the output of the command is empty"},
		{text: "-", stdin: strings.Repeat("a", clipboard.MaxSize+1), problem: "has more than 32 MB"},
	} {
		got, err := clipContent(t.Context(), []string{tc.text}, tc.file, strings.NewReader(tc.stdin))
		if tc.problem != "" {
			if err == nil || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("%q %q: err = %v, want %q", tc.text, tc.file, err, tc.problem)
			}
			continue
		}
		if err != nil || got.Type != tc.kind || string(got.Data) != tc.data {
			t.Errorf("%q %q: got %s %q, %v", tc.text, tc.file, got.Type, got.Data, err)
		}
	}
}

// A script with an empty variable must not send the clipboard.
func TestClipEmptyFile(t *testing.T) {
	setup(t)
	var out bytes.Buffer
	err := run(t.Context(), []string{"clip", "-file", "", "desktop:"}, &out, &out)
	if !errors.Is(err, errUsage) || !strings.Contains(out.String(), "the name after -file is empty") {
		t.Fatalf("%v: %s", err, out.String())
	}
}

func TestClipStopsWhileReading(t *testing.T) {
	silent, w := io.Pipe()
	defer w.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := clipContent(ctx, []string{"-"}, "", silent); err == nil {
		t.Fatal("did not stop")
	}
}

func TestClipToSeveral(t *testing.T) {
	setupTwo(t)
	desktop, renamed := listen(t, "127.0.0.2"), listen(t, "127.0.0.4")
	var out bytes.Buffer
	if err := run(t.Context(), []string{"clip", "-port", testPort, "hello", "desktop:", "desk:", "renamed:"}, &out, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	// These receivers have no desktop session, so they keep a file.
	if a, b := received(t, desktop), received(t, renamed); a != "clipboard.txt" || b != a {
		t.Errorf("received %q and %q", a, b)
	}
}

func TestClipOneDeviceFails(t *testing.T) {
	setupTwo(t)
	renamed := listen(t, "127.0.0.4")
	var out bytes.Buffer
	err := run(t.Context(), []string{"clip", "-port", testPort, "hello", "desktop:", "renamed:"}, &out, &out)
	if !errors.Is(err, errFailed) || received(t, renamed) != "clipboard.txt" {
		t.Errorf("err = %v, received %q", err, received(t, renamed))
	}
	for _, want := range []string{"✗ desktop  ", "send it again, to desktop: only\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
}
