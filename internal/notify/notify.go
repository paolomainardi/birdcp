// Package notify shows desktop notifications when the system can.
package notify

import (
	"context"
	"os/exec"
	"runtime"
	"time"
)

// Send shows a notification. Failures are ignored: a notification is a
// courtesy, and many machines have no desktop.
func Send(ctx context.Context, title, message string) {
	name, args := command(runtime.GOOS, title, message)
	if name == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, name, args...).Run()
}

// command passes the text as arguments, never as part of a script, because
// file names come from another device.
func command(goos, title, message string) (string, []string) {
	switch goos {
	case "darwin":
		return "osascript", []string{
			"-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
			"-e", "end run",
			"--", title, message,
		}
	case "linux":
		return "notify-send", []string{"--app-name=birddrop", "--", title, message}
	}
	return "", nil
}
