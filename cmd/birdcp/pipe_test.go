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
	"time"
)

func TestSplitPiped(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"a.txt", "all:dump.sql"} {
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ args, names, file, problem string }{
		{args: "- desktop:dump.sql", names: "desktop", file: "dump.sql"},
		{args: "- desktop:dump.sql laptop:", names: "desktop laptop", file: "dump.sql"},
		{args: "- desktop: all:a:b", names: "desktop all", file: "a:b"},
		{args: "- desktop:a laptop:b", problem: "cannot be both"},
		{args: "- desktop:", problem: "birdcp - desktop:<name>"},
		{args: "- desktop", problem: "birdcp - desktop:<name>"},
		{args: "-", problem: "the device is missing"},
		{args: "- :x", problem: "name is missing"},
		{args: "- desktop:/tmp/x.sql", problem: "birdcp - desktop:x.sql"},
		{args: "- desktop:..", problem: "birdcp - desktop:<name>"},
		{args: "- a.txt desktop:x", problem: "sent alone"},
		{args: "- all:dump.sql desktop:", problem: "also a file"}, // as "- *.sql desktop:" writes it
		{args: "a.txt - desktop:", problem: "sent alone"},
		{args: "- - desktop:x", problem: "sent alone"},
	} {
		names, file, err := splitPiped(strings.Fields(tc.args))
		if tc.problem != "" {
			if err == nil || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("%s: err = %v, want %q", tc.args, err, tc.problem)
			}
			continue
		}
		if err != nil || strings.Join(names, " ") != tc.names || file != tc.file {
			t.Errorf("%s: %q, %q, %v", tc.args, names, file, err)
		}
	}
}

// pipe returns the reading end of a pipe that body is written to.
func pipe(t *testing.T, body string) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	go func() {
		_, _ = io.WriteString(w, body)
		w.Close()
	}()
	return r
}

func TestSendPiped(t *testing.T) {
	setupTwo(t)
	desktop, renamed := listen(t, "127.0.0.2"), listen(t, "127.0.0.4")
	// A folder with the same name here has nothing to do with it.
	if err := os.Mkdir("dump.sql", 0o700); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("0123456789", 300_000)
	var out bytes.Buffer
	if err := runCopy(t.Context(), []string{"-port", testPort, "-", "desktop:dump.sql", "renamed:"}, pipe(t, body), &out, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, dir := range []string{desktop, renamed} {
		if got, err := os.ReadFile(filepath.Join(dir, "dump.sql")); err != nil || string(got) != body {
			t.Errorf("%d bytes, %v", len(got), err)
		}
	}
	if strings.Contains(out.String(), "dump.sql/") || strings.Contains(out.String(), "saved as") {
		t.Error(out.String())
	}
}

func TestEmptyPipeSendsNothing(t *testing.T) {
	setupTwo(t)
	desktop := listen(t, "127.0.0.2")
	err := runCopy(t.Context(), []string{"-port", testPort, "-", "desktop:x"}, pipe(t, ""), io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "wrote nothing") || received(t, desktop) != "" {
		t.Errorf("err = %v, received %q", err, received(t, desktop))
	}
}

// The command before the pipe can be silent when the user stops birdcp.
func TestStopWhileReading(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := readInput(ctx, r, func(int64) {}); err == nil || !strings.Contains(err.Error(), "nothing was sent") {
		t.Errorf("err = %v", err)
	}
}

func TestInputLeavesNoFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	f, err := readInput(t.Context(), strings.NewReader("private"), func(int64) {})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got := received(t, dir); got != "" {
		t.Errorf("%q can be opened by its name", got)
	}
}

func TestBrokenInput(t *testing.T) {
	input := io.MultiReader(strings.NewReader("half"), readerFunc(func([]byte) (int, error) { return 0, errors.New("broken") }))
	if _, err := readInput(t.Context(), input, func(int64) {}); err == nil || !strings.Contains(err.Error(), "nothing was sent") {
		t.Errorf("err = %v", err)
	}
}

type readerFunc func([]byte) (int, error)

func (r readerFunc) Read(p []byte) (int, error) { return r(p) }
