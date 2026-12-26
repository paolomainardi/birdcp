// Package notify shows desktop notifications when the system can.
package notify

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"
)

// Note is one notification.
type Note struct {
	Title, Message string
	// Path is what a click shows in Finder. Only macOS uses it. It may be empty.
	Path string
}

// Send shows a notification. Failures are ignored: a notification is a
// courtesy, and many machines have no desktop.
func Send(ctx context.Context, n Note) {
	if runtime.GOOS == "darwin" && sendWithApp(ctx, n) == nil {
		return
	}
	name, args := command(runtime.GOOS, n)
	if name == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, name, args...).Run()
}

// sendWithApp uses the app of InstallApp, when there is one.
func sendWithApp(ctx context.Context, n Note) error {
	app, err := appPath()
	if err != nil {
		return err
	}
	// The first time, the app waits until the user allows the notifications.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, contents(app, "MacOS", "birdcp"))
	cmd.Env = append(os.Environ(), "BIRDCP_TITLE="+n.Title, "BIRDCP_MESSAGE="+n.Message, "BIRDCP_PATH="+n.Path)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Wait() // it started: a second notification would not help
	return nil
}

// command passes the text as arguments, never as part of a script, because
// file names come from another device.
func command(goos string, n Note) (string, []string) {
	switch goos {
	case "darwin":
		return "osascript", []string{
			"-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
			"-e", "end run",
			"--", n.Title, n.Message,
		}
	case "linux":
		return "notify-send", []string{"--app-name=birdcp", "--", n.Title, n.Message}
	}
	return "", nil
}
