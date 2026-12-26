package notify

import (
	"slices"
	"testing"
)

func TestTextIsNeverPartOfTheScript(t *testing.T) {
	const evil = `" & (do shell script "id") & "`
	for _, goos := range []string{"darwin", "linux"} {
		_, args := command(goos, Note{Title: "birdcp", Message: evil})
		sep := slices.Index(args, "--")
		if sep < 0 || slices.Index(args, evil) < sep {
			t.Errorf("%s: %q", goos, args)
		}
	}
}
