package service

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestUnitQuotesArguments(t *testing.T) {
	got := unit([]string{"/opt/my apps/birddrop", "receive", "-inbox", `/a/$x/100%"`}, "/usr/bin:/bin")
	for _, want := range []string{
		`ExecStart="/opt/my apps/birddrop" "receive" "-inbox" "/a/$$x/100%%\""` + "\n",
		`Environment="PATH=/usr/bin:/bin"` + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
}

func TestPlistIsValidXML(t *testing.T) {
	got := plist([]string{"/Apps/<b>&/birddrop", "receive"}, "/usr/bin", "/tmp/log")
	if !strings.Contains(got, "<string>/Apps/&lt;b&gt;&amp;/birddrop</string>") {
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
