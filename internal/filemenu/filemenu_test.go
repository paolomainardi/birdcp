package filemenu

import (
	"encoding/xml"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestScriptPassesNamesAsTheyAre(t *testing.T) {
	dir := filepath.Join(t.TempDir(), `it's "$HOME" & more`)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "birdcp")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nprintf '%s\\n' \"$PATH\" \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	run := filepath.Join(dir, "run")
	if err := (entry{path: run, content: script(exe, dir), mode: 0o700}).write(); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(run, "-r", "a b", "$(id):").Output()
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Join([]string{dir, Command, "-r", "a b", "$(id):", ""}, "\n"); string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestDesktopQuote(t *testing.T) {
	for in, want := range map[string]string{
		"/home/me/run":  `"/home/me/run"`,
		"/my home/100%": `"/my home/100%%"`,
		`/a$b"c`:        `"/a\\$b\\"c"`,
		`/a\b`:          `"/a\\\\b"`,
		"/a\nb":         `"/a\nb"`,
	} {
		if got := desktopQuote(in); got != want {
			t.Errorf("desktopQuote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestInstallAndUninstall(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_DATA_HOME", root)
	t.Setenv("PATH", bin)
	for _, name := range []string{"nautilus", "thunar"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	files := func() (n int) {
		_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				n++
			}
			return err
		})
		return n
	}
	for range 2 { // a second installation replaces the first
		names, err := Install(t.Context(), "/usr/bin/birdcp", "/usr/bin")
		if err != nil {
			t.Fatal(err)
		}
		if len(names) == 0 || files() < 2 {
			t.Errorf("names %v, %d files", names, files())
		}
	}
	for range 2 {
		if err := Uninstall(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if n := files(); n != 0 {
		t.Errorf("%d files are left", n)
	}
}

func TestOwnFilesOfTheUserStay(t *testing.T) {
	root := t.TempDir()
	for _, goos := range []string{"darwin", "linux"} {
		for _, m := range managers(goos, root, script("/usr/bin/birdcp", "/usr/bin")) {
			for _, e := range m.entries {
				if err := os.MkdirAll(filepath.Dir(e.path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(e.path, []byte("mine"), 0o600); err != nil {
					t.Fatal(err)
				}
				if e.ours() || e.write() == nil {
					t.Errorf("%s: a file of the user is taken over", e.path)
				}
				if err := os.Remove(e.path); err != nil {
					t.Fatal(err)
				}
				// Not even a link of the user to a file of birdcp.
				made := filepath.Join(root, "made")
				if err := os.WriteFile(made, []byte(mark), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(made, e.path); err != nil {
					t.Fatal(err)
				}
				if e.ours() {
					t.Errorf("%s: a link of the user is taken over", e.path)
				}
				if err := os.Remove(e.path); err != nil {
					t.Fatal(err)
				}
				if err := e.write(); err != nil || !e.ours() {
					t.Errorf("%s: err %v, ours %v", e.path, err, e.ours())
				}
			}
		}
	}
}

func TestWorkflowIsValidXML(t *testing.T) {
	got := workflow(script("/Apps/<b>&/birdcp", "/usr/bin"))
	if !strings.Contains(got, "/Apps/&lt;b&gt;&amp;/birdcp") {
		t.Errorf("not escaped:\n%s", got)
	}
	for _, doc := range []string{got, workflowInfo} {
		d := xml.NewDecoder(strings.NewReader(doc))
		for {
			if _, err := d.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatal(err)
			}
		}
	}
}
