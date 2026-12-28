package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/paolomainardi/birdcp/internal/ui"
)

// page is the help of one command. The options come from its flags.
type page struct {
	about    string
	examples [][2]string // a command, and what it does
	note     string
}

// pages has every command, by its words after "birdcp". A copy has none.
var pages = map[string]page{
	"": {"Send files and folders to your other devices.", [][2]string{
		{"birdcp photo.png desktop:", "one file"},
		{"birdcp *.pdf notes.txt desk:", "several files, and a part of the device name"},
		{"birdcp -r photos desktop: laptop:", "a folder, to two devices"},
		{"birdcp report.pdf all:", "to every other device that is ready"},
		{"ls | birdcp - desktop:list.txt", "the output of a command"},
	}, "The other device chooses the folder, ~/Downloads/birdcp by default. Nothing there is replaced."},
	"status": {"Say whether this device is signed in and ready, and what is missing.", [][2]string{
		{"birdcp status", ""},
		{"birdcp status -json", "for scripts and agents"},
	}, "The exit code is 0 when the device is ready."},
	"devices": {"List your devices, and which ones can receive now.", [][2]string{
		{"birdcp devices", ""},
	}, ""},
	"login": {"Sign in to NetBird, and save the list of your devices.", [][2]string{
		{"birdcp login", "again when you add or remove a device"},
		{"birdcp login -issuer <url> -client-id <id>", "with your own identity provider"},
	}, ""},
	"clip": {"Put text or an image on the clipboard of another device.", [][2]string{
		{"birdcp clip desktop:", "what you just copied"},
		{"birdcp clip \"see you at 6\" desktop:", "this text"},
		{"birdcp clip -file logo.png desktop:", "this image, or a text file"},
		{"birdcp clip desktop: laptop:", "to two devices, or all: for every one that is ready"},
		{"git log -1 | birdcp clip - desktop:", "the output of a command"},
	}, "It replaces what is on the clipboard there. The one of this device does not change."},
	"history": {"Show what this device received, the newest first.", [][2]string{
		{"birdcp history", "from all your devices"},
		{"birdcp history desktop:", "only from one"},
		{"birdcp history -n 0", "everything"},
	}, ""},
	"receive": {"Receive files until you press Ctrl+C.", [][2]string{
		{"birdcp receive", ""},
		{"birdcp receive -inbox ~/Desktop", "in another folder"},
	}, "To receive in the background, run `birdcp service install`."},
	"service": {"Receive files in the background, also after a restart.", [][2]string{
		{"birdcp service install", "start it, and add the right-click menu"},
		{"birdcp service uninstall", "stop and remove both"},
	}, "Run `birdcp service install -h` for its options."},
	"service install": {"Receive files in the background, and add the right-click menu.", [][2]string{
		{"birdcp service install", "also after you update birdcp"},
		{"birdcp service install -inbox ~/Desktop", "receive in another folder"},
	}, "Each install replaces the one before, so pass all the options you use."},
	"service uninstall": {"Stop receiving, and remove the right-click menu.", [][2]string{
		{"birdcp service uninstall", "the files you received stay"},
	}, ""},
	"completion": {"Print the script that completes commands and devices with Tab.", [][2]string{
		{"eval \"$(birdcp completion bash)\"", "in ~/.bashrc"},
		{"eval \"$(birdcp completion zsh)\"", "in ~/.zshrc, after compinit"},
		{"birdcp completion fish | source", "in ~/.config/fish/config.fish"},
	}, "Homebrew sets this up for you."},
	"skill": {"Teach birdcp to your AI agents.", [][2]string{
		{"birdcp skill install", "install the skill"},
		{"birdcp skill", "only print it"},
	}, ""},
	"skill install": {"Install the skill that teaches birdcp to your AI agents.", [][2]string{
		{"birdcp skill install", ""},
		{"birdcp skill install -f", "after you update birdcp, replaces your changes"},
		{"birdcp skill install -path ~/.myagent/skills", "for another agent"},
	}, ""},
	"version": {"Print the version.", [][2]string{
		{"birdcp version", ""},
	}, ""},
	"sync": {"Keep a folder the same on two devices.", [][2]string{
		{"birdcp sync ~/notes desktop:", "ask desktop to sync a folder"},
		{"birdcp sync -one-way ~/photos desktop:", "only send, changes there do not come back"},
		{"birdcp sync accept", "accept a request, on the other device"},
		{"birdcp sync decline notes", "refuse it"},
		{"birdcp sync list", "how every folder is doing"},
		{"birdcp sync ignore ~/project node_modules", "leave files out"},
		{"birdcp sync restore ~/notes/todo.md", "bring back an old version"},
		{"birdcp sync conflicts", "files that both devices changed"},
		{"birdcp sync resolve ~/notes/todo.md", "choose what stays of a conflict"},
		{"birdcp sync pause", "stop for a while, and resume to go on"},
		{"birdcp sync limit 5MB", "at most 5 MB per second"},
		{"birdcp sync stop ~/notes", "stop, and keep the files"},
	}, "Run `birdcp help sync <command>` for more about one of them."},
	"sync list": {"Show the folders in sync, the requests, and what needs you.", [][2]string{
		{"birdcp sync list", ""},
		{"birdcp sync list -json", "for scripts and agents"},
	}, ""},
	"sync accept": {"Accept a folder that another device wants to sync.", [][2]string{
		{"birdcp sync accept", "choose from the requests"},
		{"birdcp sync accept notes", "this one"},
		{"birdcp sync accept notes ~/work-notes", "in another folder"},
	}, "The other device can then change and delete files in that folder."},
	"sync decline": {"Refuse a folder that another device wants to sync.", [][2]string{
		{"birdcp sync decline notes", ""},
	}, ""},
	"sync stop": {"Stop syncing a folder. The files stay on both devices.", [][2]string{
		{"birdcp sync stop ~/notes", ""},
	}, "To stop only for a while, run `birdcp sync pause ~/notes`."},
	"sync conflicts": {"List the files that both devices changed, with both versions.", [][2]string{
		{"birdcp sync conflicts", "in every folder"},
		{"birdcp sync conflicts ~/notes", "only in this one"},
	}, "Run `birdcp sync resolve <file>` to solve one."},
	"sync resolve": {"Choose what stays when both devices changed a file.", [][2]string{
		{"birdcp sync resolve ~/notes/todo.md", "see both versions and choose"},
		{"birdcp sync resolve -keep both ~/notes/todo.md", "without a question"},
	}, "What you do not keep can still come back with `birdcp sync restore`."},
	"sync ignore": {"Leave files out of a synced folder, on every device.", [][2]string{
		{"birdcp sync ignore ~/project node_modules '*.log'", "leave these out"},
		{"birdcp sync ignore ~/project", "show what is left out"},
		{"birdcp sync ignore ~/project -remove '*.log'", "sync them again"},
	}, "Files already on a device stay there. In a folder that only receives, it counts only here."},
	"sync restore": {"Bring back a file of a synced folder that was changed or deleted.", [][2]string{
		{"birdcp sync restore", "what can come back"},
		{"birdcp sync restore ~/notes/todo.md", "choose a version"},
		{"birdcp sync restore -latest ~/notes/todo.md", "the last one, without a question"},
	}, "The device that received the change keeps the last five versions, for up to 30 days."},
	"sync pause": {"Stop syncing for a while. Changes wait on both devices.", [][2]string{
		{"birdcp sync pause", "all the folders"},
		{"birdcp sync pause ~/photos", "only this one"},
	}, "Run `birdcp sync resume` to go on."},
	"sync resume": {"Go on with sync after a pause.", [][2]string{
		{"birdcp sync resume", "all the folders"},
		{"birdcp sync resume ~/photos", "only this one"},
	}, ""},
	"sync limit": {"Limit the speed of sync, in bytes per second.", [][2]string{
		{"birdcp sync limit 5MB", "at most 5 MB per second, each way"},
		{"birdcp sync limit off", "no limit"},
		{"birdcp sync limit", "show it"},
	}, "It does not slow down a copy."},
}

// newFlags returns the flags of a command, which is a key of pages.
func newFlags(command string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printPage(fs.Output(), fs) }
	return fs
}

// helpWanted is "-h". It is not a mistake, so run prints it to stdout.
type helpWanted struct{ fs *flag.FlagSet }

func (*helpWanted) Error() string { return "help" }

// parseFlags says what is wrong in one line, instead of the whole help.
func parseFlags(fs *flag.FlagSet, args []string) error {
	output := fs.Output()
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	fs.SetOutput(output)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return &helpWanted{fs}
	case err != nil:
		text := strings.Replace(err.Error(), "flag provided but not defined: ", "there is no option ", 1)
		printError(ui.New(output), fmt.Errorf("%s: run `%s`", text, strings.TrimSpace("birdcp "+fs.Name())+" -h"))
		return errUsage
	}
	return nil
}

// helpArgs turns "help sync stop" into "sync stop -h".
func helpArgs(words []string) ([]string, error) {
	command := strings.Join(words, " ")
	if command == "peers" {
		command = "devices"
	}
	if _, ok := pages[command]; !ok || command == "" {
		return nil, fmt.Errorf("birdcp has no command %q: run `birdcp help` to see them", ui.Clean(command))
	}
	return append(strings.Fields(command), "-h"), nil
}

// subcommands lists the commands one word below command, for completion.
func subcommands(command string) []string {
	var out []string
	for name, p := range pages {
		if rest, ok := strings.CutPrefix(name, command+" "); ok {
			out = append(out, rest+"\t"+p.about)
		}
	}
	slices.Sort(out)
	return out
}

func printPage(w io.Writer, fs *flag.FlagSet) {
	u, p := ui.New(w), pages[fs.Name()]
	u.Line(u.Bold(p.about))
	u.Line()
	printColumns(u, p.examples)
	var options [][2]string
	fs.VisitAll(func(f *flag.Flag) {
		value, text := flag.UnquoteUsage(f)
		name := "-" + f.Name
		if value != "" {
			name += " <" + value + ">"
		}
		if !slices.Contains([]string{"", "false", "0", "0s"}, f.DefValue) {
			value := f.DefValue
			if filepath.IsAbs(value) {
				value = shortDir(value)
			}
			text += " (default " + value + ")"
		}
		options = append(options, [2]string{name, text})
	})
	if len(options) > 0 {
		u.Line()
		u.Line(u.Bold("Options"))
		printColumns(u, options)
	}
	if p.note != "" {
		u.Line()
		u.Line(u.Text(p.note))
	}
}

func printColumns(u *ui.UI, rows [][2]string) {
	width := 0
	for _, r := range rows {
		width = max(width, len(r[0]))
	}
	for _, r := range rows {
		if r[1] == "" {
			u.Line("  ", u.Accent(r[0]))
			continue
		}
		u.Line("  ", u.Accent(ui.Pad(r[0], width)), "   ", r[1])
	}
}
