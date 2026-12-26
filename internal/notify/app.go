package notify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// macOS shows the name and the icon of the app that sends a notification, and a
// command has none. A downloaded app needs a paid signature, so birdcp compiles
// a small one on the Mac itself.
//
//go:embed app
var appSource embed.FS

const (
	appName = "birdcp.app"
	// sourceFile has the sum of the source inside the app, to know its version.
	sourceFile = "source"
)

// ErrNoTools means that this Mac cannot compile the app.
var ErrNoTools = errors.New("notifications will come from Script Editor, because the command line tools of Apple are missing: run `xcode-select --install`, then `birdcp service install` again")

func appPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "birdcp", appName), err
}

func contents(app string, parts ...string) string {
	return filepath.Join(append([]string{app, "Contents"}, parts...)...)
}

// InstallApp makes the app that sends the notifications on macOS. It leaves one
// with the same source alone: macOS could ask again for the permission.
func InstallApp(ctx context.Context) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	app, err := appPath()
	if err != nil {
		return err
	}
	files, sum := map[string][]byte{}, sha256.New()
	for _, name := range []string{"birdcp.m", "birdcp.icns", "Info.plist"} {
		if files[name], err = appSource.ReadFile("app/" + name); err != nil {
			return err
		}
		sum.Write(files[name])
	}
	version := []byte(hex.EncodeToString(sum.Sum(nil)))
	if have, err := os.ReadFile(contents(app, "Resources", sourceFile)); err == nil && bytes.Equal(have, version) {
		return nil
	}
	// Without the tools, xcrun would open a window that offers to install them.
	if exec.CommandContext(ctx, "xcode-select", "-p").Run() != nil {
		return ErrNoTools
	}
	if err := os.MkdirAll(filepath.Dir(app), 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(app), ".app-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	source, made := filepath.Join(tmp, "birdcp.m"), filepath.Join(tmp, appName)
	for _, dir := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(contents(made, dir), 0o700); err != nil {
			return err
		}
	}
	for path, data := range map[string][]byte{
		source:                       files["birdcp.m"],
		contents(made, "Info.plist"): files["Info.plist"],
		contents(made, "Resources", "birdcp.icns"): files["birdcp.icns"],
		contents(made, "Resources", sourceFile):    version,
	} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return err
		}
	}
	if err := run(ctx, "xcrun", "clang", "-fobjc-arc", "-O2", "-mmacosx-version-min=12.0",
		"-framework", "AppKit", "-framework", "UserNotifications", source, "-o", contents(made, "MacOS", "birdcp")); err != nil {
		return err
	}
	if err := run(ctx, "codesign", "--force", "--sign", "-", made); err != nil {
		return err
	}
	if err := os.RemoveAll(app); err != nil {
		return err
	}
	return os.Rename(made, app)
}

// UninstallApp removes what InstallApp made.
func UninstallApp() error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	app, err := appPath()
	if err != nil {
		return err
	}
	return os.RemoveAll(app)
}

func run(ctx context.Context, name string, args ...string) error {
	if out, err := exec.CommandContext(ctx, name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, bytes.TrimSpace(out))
	}
	return nil
}
