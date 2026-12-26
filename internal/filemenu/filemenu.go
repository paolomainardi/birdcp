// Package filemenu adds "Send with birdcp" to the right-click menu of Finder
// and of the Linux file managers.
package filemenu

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// Title is the text of the menu entry.
	Title = "Send with birdcp"
	// Command is the hidden birdcp command that the menu entries run.
	Command = "__send"
)

// entry is one file or link of the menu.
type entry struct {
	path    string
	content string
	link    string
	mode    os.FileMode
}

// manager is a file manager and what it needs to show the entry.
type manager struct {
	name    string
	command string // empty when it is always there
	entries []entry
	// remove is the path to delete when it is not the entries themselves.
	remove string
}

// Install adds the menu entry to the file managers of this device and returns
// their names. exe is the birdcp to run, and path the PATH it needs: a desktop
// starts programs with a short one.
func Install(ctx context.Context, exe, path string) ([]string, error) {
	if err := Uninstall(ctx); err != nil {
		return nil, err
	}
	root, err := dataDir(runtime.GOOS)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, m := range managers(runtime.GOOS, root, script(exe, path)) {
		if m.command != "" {
			if _, err := exec.LookPath(m.command); err != nil {
				continue
			}
		}
		for _, e := range m.entries {
			if err := e.write(); err != nil {
				return names, err
			}
		}
		names = append(names, m.name)
	}
	refresh(ctx)
	return names, nil
}

// Uninstall removes the menu entry from all file managers.
func Uninstall(ctx context.Context) error {
	root, err := dataDir(runtime.GOOS)
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range managers(runtime.GOOS, root, "") {
		if m.remove != "" {
			errs = append(errs, os.RemoveAll(m.remove))
			continue
		}
		for _, e := range m.entries {
			if err := os.Remove(e.path); !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	refresh(ctx)
	return errors.Join(errs...)
}

func (e entry) write() error {
	if err := os.MkdirAll(filepath.Dir(e.path), 0o750); err != nil {
		return err
	}
	if e.link != "" {
		if err := os.Remove(e.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return os.Symlink(e.link, e.path)
	}
	return os.WriteFile(e.path, []byte(e.content), e.mode)
}

func dataDir(goos string) (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); goos == "linux" && filepath.IsAbs(dir) {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if goos == "darwin" {
		return filepath.Join(home, "Library", "Services"), err
	}
	return filepath.Join(home, ".local", "share"), err
}

func managers(goos, root, script string) []manager {
	if goos == "darwin" {
		dir := filepath.Join(root, Title+".workflow")
		return []manager{{name: "Finder", remove: dir, entries: []entry{
			{path: filepath.Join(dir, "Contents", "Info.plist"), content: workflowInfo, mode: 0o600},
			{path: filepath.Join(dir, "Contents", "document.wflow"), content: workflow(script), mode: 0o600},
		}}}
	}
	// The other formats each quote a command in their own way, so all of them
	// run this one script.
	run := entry{path: filepath.Join(root, "birdcp", "send-from-menu"), content: script, mode: 0o700}
	command := desktopQuote(run.path)
	return []manager{
		{name: "Files", command: "nautilus", entries: []entry{
			run,
			{path: filepath.Join(root, "nautilus", "scripts", Title), link: run.path},
		}},
		{name: "Nemo", command: "nemo", entries: []entry{
			run,
			{path: filepath.Join(root, "nemo", "actions", "birdcp.nemo_action"), mode: 0o600, content: `[Nemo Action]
Name=` + Title + `
Comment=Copy to another of your devices
Exec=` + command + ` %F
Icon-Name=document-send
Selection=NotNone
Extensions=any;
`},
		}},
		// KDE ignores a menu file that is not executable.
		{name: "Dolphin", command: "dolphin", entries: []entry{
			run,
			{path: filepath.Join(root, "kio", "servicemenus", "birdcp.desktop"), mode: 0o700, content: `[Desktop Entry]
Type=Service
MimeType=application/octet-stream;inode/directory;
Actions=send;

[Desktop Action send]
Name=` + Title + `
Icon=document-send
Exec=` + command + ` %F
`},
		}},
		// Without a MimeType, Thunar shows the entry for all files and folders.
		{name: "Thunar", command: "thunar", entries: []entry{
			run,
			{path: filepath.Join(root, "Thunar", "sendto", "birdcp.desktop"), mode: 0o600, content: `[Desktop Entry]
Type=Application
Name=` + Title + `
Icon=document-send
Exec=` + command + ` %F
`},
		}},
	}
}

func script(exe, path string) string {
	return "#!/bin/sh\n" +
		"# Written by `birdcp service install`.\n" +
		"PATH=" + shellQuote(path) + "\n" +
		"export PATH\n" +
		"exec " + shellQuote(exe) + " " + Command + ` "$@"` + "\n"
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// desktopQuote follows the rules for Exec in a desktop entry: quoted first,
// then escaped as a string value.
func desktopQuote(s string) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`, "%", "%%").Replace(s)
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}

// refresh tells macOS to read the menu entries again. It also does so by
// itself later, so a failure does not matter.
func refresh(ctx context.Context) {
	if runtime.GOOS != "darwin" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "/System/Library/CoreServices/pbs", "-update").Run()
}

const plistHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
`

const workflowInfo = plistHeader + `<dict>
  <key>NSServices</key>
  <array>
    <dict>
      <key>NSMenuItem</key>
      <dict>
        <key>default</key>
        <string>` + Title + `</string>
      </dict>
      <key>NSMessage</key>
      <string>runWorkflowAsService</string>
      <key>NSRequiredContext</key>
      <dict>
        <key>NSApplicationIdentifier</key>
        <string>com.apple.finder</string>
      </dict>
      <key>NSSendFileTypes</key>
      <array>
        <string>public.item</string>
      </array>
    </dict>
  </array>
</dict>
</plist>
`

// workflow is an Automator quick action with one step: run the script with
// the selected files as arguments.
func workflow(script string) string {
	var command strings.Builder
	_ = xml.EscapeText(&command, []byte(script))
	return plistHeader + `<dict>
  <key>AMApplicationBuild</key>
  <string>523</string>
  <key>AMApplicationVersion</key>
  <string>2.10</string>
  <key>AMDocumentVersion</key>
  <string>2</string>
  <key>actions</key>
  <array>
    <dict>
      <key>action</key>
      <dict>
        <key>AMAccepts</key>
        <dict>
          <key>Container</key>
          <string>List</string>
          <key>Optional</key>
          <true/>
          <key>Types</key>
          <array>
            <string>com.apple.cocoa.string</string>
          </array>
        </dict>
        <key>AMActionVersion</key>
        <string>2.0.3</string>
        <key>AMApplication</key>
        <array>
          <string>Automator</string>
        </array>
        <key>AMProvides</key>
        <dict>
          <key>Container</key>
          <string>List</string>
          <key>Types</key>
          <array>
            <string>com.apple.cocoa.string</string>
          </array>
        </dict>
        <key>ActionBundlePath</key>
        <string>/System/Library/Automator/Run Shell Script.action</string>
        <key>ActionName</key>
        <string>Run Shell Script</string>
        <key>ActionParameters</key>
        <dict>
          <key>COMMAND_STRING</key>
          <string>` + command.String() + `</string>
          <key>CheckedForUserDefaultShell</key>
          <true/>
          <key>inputMethod</key>
          <integer>1</integer>
          <key>shell</key>
          <string>/bin/sh</string>
          <key>source</key>
          <string></string>
        </dict>
        <key>BundleIdentifier</key>
        <string>com.apple.RunShellScript</string>
        <key>CFBundleVersion</key>
        <string>2.0.3</string>
        <key>Class Name</key>
        <string>RunShellScriptAction</string>
        <key>InputUUID</key>
        <string>5B0C3C0E-6C0F-4B43-9D55-0E0B5A3C7A01</string>
        <key>OutputUUID</key>
        <string>5B0C3C0E-6C0F-4B43-9D55-0E0B5A3C7A02</string>
        <key>UUID</key>
        <string>5B0C3C0E-6C0F-4B43-9D55-0E0B5A3C7A03</string>
      </dict>
    </dict>
  </array>
  <key>connectors</key>
  <dict/>
  <key>workflowMetaData</key>
  <dict>
    <key>serviceApplicationBundleID</key>
    <string>com.apple.finder</string>
    <key>serviceInputTypeIdentifier</key>
    <string>com.apple.Automator.fileSystemObject</string>
    <key>serviceOutputTypeIdentifier</key>
    <string>com.apple.Automator.nothing</string>
    <key>serviceProcessesInput</key>
    <integer>0</integer>
    <key>workflowTypeIdentifier</key>
    <string>com.apple.Automator.servicesMenu</string>
  </dict>
</dict>
</plist>
`
}
