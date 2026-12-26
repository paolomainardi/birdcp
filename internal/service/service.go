// Package service runs the receiver in the background as the current user,
// with systemd on Linux and launchd on macOS.
package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	unitName = "birdcp.service"
	label    = "io.github.paolomainardi.birdcp"
)

// Install writes the service definition and starts it. args are the
// arguments of the birdcp command the service runs.
func Install(ctx context.Context, args []string) (string, error) {
	exe, err := Executable(os.Args[0])
	if err != nil {
		return "", err
	}
	path, err := definitionPath(runtime.GOOS)
	if err != nil {
		return "", err
	}
	command := append([]string{exe}, args...)
	var content string
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		// launchd hands services a short PATH that misses Homebrew and /usr/local.
		content = plist(command, os.Getenv("PATH"), filepath.Join(home, "Library", "Logs", "birdcp.log"))
	} else {
		content = unit(command, os.Getenv("PATH"))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		if err := unload(ctx); err != nil {
			return path, err
		}
		return path, run(ctx, "launchctl", "bootstrap", domain(), path)
	}
	if err := run(ctx, "systemctl", "--user", "daemon-reload"); err != nil {
		return path, err
	}
	if err := run(ctx, "systemctl", "--user", "enable", unitName); err != nil {
		return path, err
	}
	return path, run(ctx, "systemctl", "--user", "restart", unitName)
}

// Executable is the path the user runs birdcp with. Package managers keep that
// one across upgrades, while the file it links to moves to another directory.
func Executable(arg0 string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	// LookPath returns names with a slash as they are.
	path, err := exec.LookPath(arg0)
	if err != nil {
		return exe, nil
	}
	if path, err = filepath.Abs(path); err != nil {
		return exe, nil
	}
	running, errRunning := os.Stat(exe)
	found, errFound := os.Stat(path)
	if errRunning != nil || errFound != nil || !os.SameFile(running, found) {
		return exe, nil
	}
	return path, nil
}

// Uninstall stops the service and removes its definition.
func Uninstall(ctx context.Context) error {
	path, err := definitionPath(runtime.GOOS)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return errors.New("the service is not installed")
	}
	if runtime.GOOS == "darwin" {
		if err := unload(ctx); err != nil {
			return err
		}
		return os.Remove(path)
	}
	if err := run(ctx, "systemctl", "--user", "disable", "--now", unitName); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return run(ctx, "systemctl", "--user", "daemon-reload")
}

// unload stops the launchd job, if there is one, and waits until it is gone:
// launchd refuses to load a job again while the old one is ending.
func unload(ctx context.Context) error {
	job := domain() + "/" + label
	if on, err := loaded(ctx, job); err != nil || !on {
		return err
	}
	bootout := run(ctx, "launchctl", "bootout", job)
	for range 50 {
		if on, err := loaded(ctx, job); err != nil || !on {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.Join(errors.New("the running service did not stop"), bootout)
}

// loaded asks launchd for a job. Only its "not found" answer means that the
// job is not there; any other failure is an error.
func loaded(ctx context.Context, job string) (bool, error) {
	const notFound = 113
	err := run(ctx, "launchctl", "print", job)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == notFound {
		return false, nil
	}
	return err == nil, err
}

func definitionPath(goos string) (string, error) {
	switch goos {
	case "linux":
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "systemd", "user", unitName), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), nil
	}
	return "", fmt.Errorf("birdcp cannot install a service on %s", goos)
}

func domain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return nil
}

func unit(command []string, path string) string {
	quoted := make([]string, len(command))
	for i, arg := range command {
		// "$" starts a variable in ExecStart only.
		quoted[i] = strings.ReplaceAll(unitQuote(arg), "$", "$$")
	}
	return `[Unit]
Description=birdcp receiver

[Service]
ExecStart=` + strings.Join(quoted, " ") + `
Environment=` + unitQuote("PATH="+path) + `
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes

[Install]
WantedBy=default.target
`
}

func unitQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "\n", `\n`).Replace(s) + `"`
}

func plist(command []string, path, log string) string {
	var args strings.Builder
	for _, arg := range command {
		args.WriteString("\n    <string>" + escape(arg) + "</string>")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>` + label + `</string>
  <key>ProgramArguments</key>
  <array>` + args.String() + `
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>` + escape(path) + `</string>
  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardErrorPath</key>
  <string>` + escape(log) + `</string>
</dict>
</plist>
`
}

func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
