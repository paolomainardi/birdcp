package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
	"github.com/paolomainardi/birdcp/internal/syncing"
	"github.com/paolomainardi/birdcp/internal/ui"
)

//go:embed completions
var completions embed.FS

var shells = []string{"bash", "fish", "zsh"}

func runCompletion(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("completion", stderr)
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
	isCopy, syncCommand := false, ""
	switch command {
	case "devices", "peers":
		portFlag(fs)
	case "status":
		fs.Bool("json", false, "print the state as JSON, for scripts and agents")
	case "clip":
		portFlag(fs)
		clipFileFlag(fs)
	case "history":
		historyFlags(fs)
	case "receive":
		_, _ = receiveFlags(fs)
	case "login":
		loginFlags(fs)
	case "sync":
		if len(words) == 1 && !strings.HasPrefix(current, "-") {
			return []string{
				"list\tshow the folders in sync, and the requests", "accept\taccept a request", "decline\trefuse a request",
				"conflicts\tlist the files that both devices changed", "resolve\tchoose what stays of a conflict",
				"ignore\tleave files out of a folder", "restore\tbring back an old version of a file", "stop\tstop syncing a folder, and keep the files",
				"pause\tstop for a while, one folder or all", "resume\tgo on after a pause", "limit\tlimit the speed of sync", completeFiles,
			}
		}
		syncCommand = "sync"
		if len(words) > 1 && slices.Contains([]string{"list", "accept", "decline", "conflicts", "resolve", "ignore", "restore", "stop", "pause", "resume", "limit"}, words[1]) {
			syncCommand, words = words[1], words[1:]
		}
		switch syncCommand {
		case "sync":
			syncFlags(fs)
		case "list":
			listFlag(fs)
		case "accept":
			acceptFlags(fs)
		case "decline":
			fromFlag(fs)
		case "conflicts":
			conflictsFlags(fs)
		case "resolve":
			keepFlag(fs)
		case "ignore":
			ignoreFlags(fs)
		case "restore":
			restoreFlags(fs)
		}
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
	case "version":
		return nil
	case "help":
		var out []string
		for name, p := range pages {
			if rest, ok := strings.CutPrefix(name, strings.Join(append(words[1:], ""), " ")); ok && rest != "" && !strings.Contains(rest, " ") {
				out = append(out, rest+"\t"+p.about)
			}
		}
		slices.Sort(out)
		return out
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
		if !isFlag || name == "" { // "-" alone is the output of a command
			positional++
			continue
		}
		if takesValue(fs, name) {
			if i++; i == len(words) {
				if slices.Contains([]string{"inbox", "path", "file"}, strings.TrimPrefix(name, "-")) {
					return []string{completeFiles}
				}
				if name == "from" {
					return deviceCandidates(list(), "")
				}
				if name == "keep" {
					return keepChoices
				}
				return nil
			}
		}
	}
	switch {
	case strings.HasPrefix(current, "-"):
		return flagCandidates(fs)
	case command == "clip" && positional == 1 && !strings.HasSuffix(words[len(words)-1], ":"),
		(command == "clip" || command == "history") && positional == 0:
		return deviceCandidates(list(), ":")
	case syncCommand == "list":
		return nil
	case syncCommand == "accept" && positional == 1:
		return []string{completeFiles} // the folder to use
	case syncCommand == "ignore":
		return ignoreCandidates(words)
	case syncCommand != "" && syncCommand != "sync":
		if positional > 0 {
			return nil
		}
		out := syncCandidates(syncCommand)
		if slices.Contains([]string{"resolve", "restore"}, syncCommand) {
			out = append(out, completeFiles)
		}
		return out
	case !isCopy && syncCommand == "":
		return nil
	}
	if positional == 0 {
		return []string{completeFiles}
	}
	if isCopy {
		return targetCandidates(words, list())
	}
	return append(deviceCandidates(list(), ":"), completeFiles)
}

// targetCandidates offers the devices that are not in words yet. After the
// first one, only devices can follow.
func targetCandidates(words []string, list []devices.Device) []string {
	var used []string
	for _, word := range words {
		if word == ":" && len(used) > 0 { // bash splits "desktop:" in two
			used[len(used)-1] += word
			continue
		}
		used = append(used, word)
	}
	piped := slices.Contains(words, pipedInput)
	if piped {
		for i, word := range used { // each one can be "device:name"
			if device, _, ok := strings.Cut(word, ":"); ok {
				used[i] = device + ":"
			}
		}
	}
	out := deviceCandidates(list, ":")
	if !namedAll(list) {
		out = append(out, allDevices+":\tevery other device that is ready")
	}
	out = slices.DeleteFunc(out, func(c string) bool {
		name, _, _ := strings.Cut(c, "\t")
		return slices.Contains(used, name)
	})
	if piped || slices.ContainsFunc(used, isTarget) {
		return out
	}
	return append(out, completeFiles)
}

func deviceCandidates(list []devices.Device, end string) []string {
	out := make([]string, len(list))
	for i, d := range list {
		out[i] = d.Name + end + "\t" + d.OS
	}
	return out
}

// syncCandidates offers the folders to stop, pause or resume, or the requests
// to answer.
func syncCandidates(command string) []string {
	store, err := syncing.DefaultStore()
	if err != nil {
		return nil
	}
	st, err := store.Load()
	if err != nil {
		return nil
	}
	var out []string
	if command == "restore" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		list, _ := allKept(ctx, store, st.Folders, ui.New(io.Discard))
		for _, k := range list[:min(len(list), maxKept)] {
			if k.Path() == ui.Clean(k.Path()) { // the shell scripts read lines
				out = append(out, k.Path()+"\treplaced "+when(k.Versions[0].Replaced))
			}
		}
		return out
	}
	if command == "resolve" {
		return completeConflicts(st)
	}
	switch command {
	case "limit":
		return []string{"off\tremove the limit", "1MB\t1 MB per second", "5MB\t5 MB per second"}
	case "stop", "pause", "resume", "conflicts", "ignore":
		for _, f := range st.Folders {
			if command != "pause" && command != "resume" || f.Paused == (command == "resume") {
				out = append(out, f.Path+"\tin sync with "+f.Peers[0].Device)
			}
		}
		return out
	}
	for _, r := range st.Requests {
		out = append(out, r.Name+"\tfrom "+r.From.Device)
	}
	return out
}

func flagCandidates(fs *flag.FlagSet) []string {
	var out []string
	fs.VisitAll(func(f *flag.Flag) {
		_, help := flag.UnquoteUsage(f)
		out = append(out, "-"+f.Name+"\t"+help)
	})
	return out
}

func takesValue(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(strings.TrimPrefix(name, "-"))
	if f == nil { // unknown, or written as -name=value
		return false
	}
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !ok || !b.IsBoolFlag()
}
