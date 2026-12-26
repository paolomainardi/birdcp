package main

import (
	"embed"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/paolomainardi/birdcp/internal/devices"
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
	script, err := completions.ReadFile("completions/birdcp." + fs.Arg(0))
	if err != nil {
		return err
	}
	_, err = stdout.Write(script)
	return err
}

// completeFiles tells the shell script to add file names to the candidates.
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
	if len(args) < 2 && (len(args) == 0 || !strings.HasPrefix(args[0], "-")) {
		out := []string{"help\tshow the help"}
		for _, c := range commandList {
			out = append(out, c.name+"\t"+c.text)
		}
		return append(out, completeFiles)
	}
	command, words, current := args[0], args[:len(args)-1], args[len(args)-1]
	fs := newFlags("", io.Discard)
	isCopy := false
	switch command {
	case "devices", "peers":
		portFlag(fs)
	case "receive":
		_, _ = receiveFlags(fs)
	case "login":
		loginFlags(fs)
	case "completion":
		if len(words) == 1 {
			return shells
		}
		return nil
	case "service":
		if len(words) == 1 {
			return []string{"install\tstart receiving in the background", "uninstall\tstop and remove the service"}
		}
		if words[1] != "install" {
			return nil
		}
		words = words[1:]
		_, _ = receiveFlags(fs)
		menuFlag(fs)
	case "skill":
		if len(words) == 1 {
			return []string{"install\tinstall it for your agents"}
		}
		words = words[1:]
		skillFlags(fs)
	case "version", "help":
		return nil
	default:
		isCopy = true
		portFlag(fs)
		recursiveFlag(fs)
	}
	if !isCopy {
		words = words[1:]
	}

	positional := 0
	for i := 0; i < len(words); i++ {
		name, isFlag := strings.CutPrefix(words[i], "-")
		if !isFlag {
			positional++
			continue
		}
		if takesValue(fs, name) {
			if i++; i == len(words) {
				if slices.Contains([]string{"inbox", "path"}, strings.TrimPrefix(name, "-")) {
					return []string{completeFiles}
				}
				return nil
			}
		}
	}
	switch {
	case strings.HasPrefix(current, "-"):
		var out []string
		fs.VisitAll(func(f *flag.Flag) {
			_, help := flag.UnquoteUsage(f)
			out = append(out, "-"+f.Name+"\t"+help)
		})
		return out
	case !isCopy:
		return nil
	}
	var out []string
	if positional > 0 {
		for _, d := range list() {
			out = append(out, d.Name+":\t"+d.OS)
		}
	}
	return append(out, completeFiles)
}

func takesValue(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(strings.TrimPrefix(name, "-"))
	if f == nil { // unknown, or written as -name=value
		return false
	}
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !ok || !b.IsBoolFlag()
}
