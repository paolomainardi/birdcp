package filemenu

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"runtime"
	"slices"
	"strings"
)

// ErrNoDialog means this desktop has no program to show a list.
var ErrNoDialog = errors.New("install zenity or kdialog to choose a device")

// CanChoose tells whether Choose can show its dialog.
func CanChoose() bool {
	_, err := dialog(runtime.GOOS, "", nil)
	return err == nil
}

// Choose asks for one of the names in a dialog. It returns "" when the user
// closes it.
func Choose(ctx context.Context, question string, names []string) (string, error) {
	args, err := dialog(runtime.GOOS, question, names)
	if err != nil {
		return "", err
	}
	out, err := exec.CommandContext(ctx, args[0], args[1:]...).Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		// Closing the dialog is exit code 1 on Linux.
		if runtime.GOOS == "linux" && exit.ExitCode() == 1 {
			return "", nil
		}
		return "", errors.New("the device dialog failed: " + string(bytes.TrimSpace(exit.Stderr)))
	}
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(string(out))
	if !slices.Contains(names, name) { // "false" on macOS
		return "", nil
	}
	return name, nil
}

func dialog(goos, question string, names []string) ([]string, error) {
	if goos == "darwin" {
		return append([]string{
			"osascript",
			"-e", "on run argv",
			"-e", "tell current application to activate",
			"-e", `choose from list (rest of argv) with title "birdcp" with prompt (item 1 of argv) OK button name "Send"`,
			"-e", "end run",
			"--", question,
		}, names...), nil
	}
	if _, err := exec.LookPath("zenity"); err == nil {
		return append([]string{
			"zenity", "--list", "--title=birdcp", "--text=" + question,
			"--column=Device", "--hide-header", "--ok-label=Send", "--width=360", "--height=320",
		}, names...), nil
	}
	if _, err := exec.LookPath("kdialog"); err == nil {
		args := []string{"kdialog", "--title", "birdcp", "--menu", question}
		for _, name := range names {
			args = append(args, name, name) // the value, then its text
		}
		return args, nil
	}
	return nil, ErrNoDialog
}
