package service

import (
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnitQuotesArguments(t *testing.T) {
	got := unit([]string{"/opt/my apps/birdcp", "receive", "-inbox", `/a/$x/100%"`}, "/usr/bin:/bin")
	for _, want := range []string{
		`ExecStart="/opt/my apps/birdcp" "receive" "-inbox" "/a/$$x/100%%\""` + "\n",
		`Environment="PATH=/usr/bin:/bin"` + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
}

func TestPlistIsValidXML(t *testing.T) {
	got := plist([]string{"/Apps/<b>&/birdcp", "receive"}, "/usr/bin", "/tmp/log")
	if !strings.Contains(got, "<string>/Apps/&lt;b&gt;&amp;/birdcp</string>") {
		t.Errorf("not escaped:\n%s", got)
	}
	d := xml.NewDecoder(strings.NewReader(got))
	for {
		if _, err := d.Token(); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

func TestExecutableKeepsTheLink(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	link := filepath.Join(dir, "birdcp-link")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other")
	if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for arg0, want := range map[string]string{"birdcp-link": link, link: link, "other": exe, "missing": exe} {
		if got, err := Executable(arg0); err != nil || got != want {
			t.Errorf("Executable(%q) = %q, %v, want %q", arg0, got, err, want)
		}
	}
}
