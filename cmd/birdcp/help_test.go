package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every command that reads options has a page, with a sentence and examples.
func TestEveryCommandHasAPage(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	used := []string{"sync pause", "sync resume"} // built from a variable
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`newFlags\("([^"]*)", stderr\)`).FindAllStringSubmatch(string(text), -1) {
			used = append(used, m[1])
		}
	}
	for _, c := range commandList {
		used = append(used, c.name)
	}
	for _, name := range used {
		if p := pages[name]; p.about == "" || len(p.examples) == 0 {
			t.Errorf("%q has no help page", name)
		}
	}
}

func TestHelp(t *testing.T) {
	setup(t)
	for name, p := range pages {
		words := strings.Fields(name)
		ways := [][]string{append([]string{"help"}, words...), append(words, "-h"), append(words, "--help")}
		if name == "" {
			ways = [][]string{{"a.txt", "-h", "desktop:"}}
		}
		for _, args := range ways {
			var out, errOut bytes.Buffer
			if err := run(t.Context(), args, &out, &errOut); err != nil || errOut.Len() != 0 {
				t.Errorf("%v: %v, %q", args, err, errOut.String())
			}
			if !strings.HasPrefix(out.String(), p.about+"\n\n  ") {
				t.Errorf("%v: got %q", args, out.String())
			}
			for line := range strings.Lines(out.String()) {
				if len([]rune(line)) > 101 {
					t.Errorf("%v: too wide: %s", args, line)
				}
			}
		}
	}
}

func TestHelpMistakes(t *testing.T) {
	setup(t)
	for args, want := range map[string]string{
		"help nope":         `no command "nope"`,
		"clip -x desktop:":  "there is no option -x\n  → run `birdcp clip -h`",
		"a.txt -x desktop:": "run `birdcp -h`",
	} {
		var out bytes.Buffer
		err := run(t.Context(), strings.Fields(args), &out, &out)
		if !errors.Is(err, errUsage) || !strings.Contains(strings.ReplaceAll(out.String(), "`", "`"), want) {
			t.Errorf("%s: %v, %q", args, err, out.String())
		}
	}
}
