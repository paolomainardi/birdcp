package clipboard

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// readScript says what is on the clipboard, and writes an image to a file.
// Applications that copy an image as TIFF only are common, so it converts it.
const readScript = `ObjC.import("AppKit")
function run(argv) {
  const board = $.NSPasteboard.generalPasteboard
  const types = ObjC.deepUnwrap(board.types) || []
  if (types.includes("org.nspasteboard.ConcealedType")) return "secret"
  if (types.includes("public.file-url")) return "file"
  if (types.includes("public.utf8-plain-text")) return "text"
  const type = ["public.png", "public.tiff"].find(t => types.includes(t))
  if (!type) return types.length ? "other" : "empty"
  let data = board.dataForType(type)
  if (type === "public.tiff") {
    const png = 4 // NSBitmapImageFileTypePNG
    data = $.NSBitmapImageRep.imageRepWithData(data).representationUsingTypeProperties(png, $({}))
  }
  if (!data.writeToFileAtomically($(argv[0]), true)) throw new Error("the image could not be read")
  return "image"
}`

const writeScript = `ObjC.import("AppKit")
function run(argv) {
  const data = $.NSData.dataWithContentsOfFile($(argv[0]))
  const board = $.NSPasteboard.generalPasteboard
  board.clearContents
  if (!board.setDataForType(data, $("public.png"))) throw new Error("the clipboard refused the image")
}`

func osascript(ctx context.Context, script, path string) (string, error) {
	out, err := call{output: true}.run(ctx, "osascript", "-l", "JavaScript", "-e", script, "--", path)
	return strings.TrimSpace(string(out)), err
}

// macText makes pbcopy and pbpaste use UTF-8: a service has no locale.
func macText() []string { return append(os.Environ(), "LC_ALL=en_US.UTF-8") }

// withImage gives use a path in a directory that only this user can enter.
func withImage(use func(path string) error) error {
	dir, err := os.MkdirTemp("", "birdcp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	return use(filepath.Join(dir, "clipboard.png"))
}

func readMac(ctx context.Context) (Content, error) {
	c := Content{Type: PNG}
	err := withImage(func(path string) error {
		what, err := osascript(ctx, readScript, path)
		if err != nil {
			return err
		}
		switch what {
		case "image":
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if info.Size() > MaxSize {
				return ErrLarge
			}
			c.Data, err = os.ReadFile(path)
			return err
		case "text":
			c.Type = Text
			c.Data, err = call{output: true, env: macText()}.run(ctx, "pbpaste", "-Prefer", "txt")
			return err
		case "secret":
			return ErrSecret
		case "file":
			return ErrFile
		case "empty":
			return ErrEmpty
		}
		return ErrOther
	})
	return c, err
}

func writeMac(ctx context.Context, c Content) error {
	if c.Type == Text {
		_, err := call{stdin: c.Data, env: macText()}.run(ctx, "pbcopy")
		return err
	}
	return withImage(func(path string) error {
		if err := os.WriteFile(path, c.Data, 0o600); err != nil {
			return err
		}
		_, err := osascript(ctx, writeScript, path)
		return err
	})
}
