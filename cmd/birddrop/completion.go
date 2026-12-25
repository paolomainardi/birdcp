package main

import (
	"embed"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/paolomainardi/birddrop/internal/devices"
)

//go:embed completions
var completions embed.FS

var shells = []string{"bash", "fish", "zsh"}

func runCompletion(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("completion bash|fish|zsh", stderr)
	if err := parse(fs, args, 1, 1); err != nil {
		return err
	}
	if !slices.Contains(shells, fs.Arg(0)) {
		fs.Usage()
		return errUsage
	}
	script, err := completions.ReadFile("completions/birddrop." + fs.Arg(0))
	if err != nil {
		return err
	}
	_, err = stdout.Write(script)
	return err
}

// completeFiles tells the shell script to complete file names.
const completeFiles = ":files"

// runComplete prints one candidate per line, with a description after a tab.
// The last argument is the word being completed.
func runComplete(args []string, stdout io.Writer) error {
	for _, c := range candidates(args, loadDevices) {
		if c == completeFiles || len(args) == 0 || strings.HasPrefix(c, args[len(args)-1]) {
			fmt.Fprintln(stdout, c)
		}
	}
	return nil
}

func loadDevices() []devices.Device {
	path, err := devices.DefaultPath()
	if err != nil {
		return nil
	}
	snap, err := devices.Load(path)
	if err != nil {
		return nil
	}
	return snap.Devices
}

func candidates(args []string, list func() []devices.Device) []string {
	if len(args) < 2 {
		out := []string{"help\tshow the help"}
		for _, c := range commandList {
			out = append(out, c.name+"\t"+c.text)
		}
		return out
	}
	command, words, current := args[0], args[1:len(args)-1], args[len(args)-1]
	fs := newFlags("", io.Discard)
	switch command {
	case "send", "devices":
		portFlag(fs)
	case "receive":
		_, _ = receiveFlags(fs)
	case "login":
		loginFlags(fs)
	case "completion":
		if len(words) == 0 {
			return shells
		}
		return nil
	case "service":
		if len(words) == 0 {
			return []string{"install\tstart receiving in the background", "uninstall\tstop and remove the service"}
		}
		if words[0] != "install" {
			return nil
		}
		words = words[1:]
		_, _ = receiveFlags(fs)
	default:
		return nil
	}

	positional := 0
	for i := 0; i < len(words); i++ {
		name, isFlag := strings.CutPrefix(words[i], "-")
		if !isFlag || positional > 0 {
			positional++
			continue
		}
		if takesValue(fs, name) {
			if i++; i == len(words) {
				if strings.TrimPrefix(name, "-") == "inbox" {
					return []string{completeFiles}
				}
				return nil
			}
		}
	}
	switch {
	case strings.HasPrefix(current, "-") && positional == 0:
		var out []string
		fs.VisitAll(func(f *flag.Flag) {
			_, help := flag.UnquoteUsage(f)
			out = append(out, "-"+f.Name+"\t"+help)
		})
		return out
	case command == "send" && positional == 0:
		var out []string
		for _, d := range list() {
			out = append(out, d.Name+"\t"+d.OS)
		}
		return out
	case command == "send":
		return []string{completeFiles}
	}
	return nil
}

func takesValue(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(strings.TrimPrefix(name, "-"))
	if f == nil { // unknown, or written as -name=value
		return false
	}
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !ok || !b.IsBoolFlag()
}
