package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/paolomainardi/birdcp/internal/ui"
	"github.com/paolomainardi/birdcp/skills"
)

func skillFlags(fs *flag.FlagSet) (path *string, force *bool) {
	return fs.String("path", "", "skills `directory` of another agent"),
		fs.Bool("f", false, "replace a skill that is different")
}

func runSkill(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "install" {
		if err := parse(newFlags("skill [install]", stderr), args, 0, 0); err != nil {
			return err
		}
		_, err := io.WriteString(stdout, skills.Birdcp)
		return err
	}
	flags := newFlags("skill install [options]", stderr)
	path, force := skillFlags(flags)
	if err := parse(flags, args[1:], 0, 0); err != nil {
		return err
	}
	dirs := []string{*path}
	if *path == "" {
		var err error
		if dirs, err = skillDirs(); err != nil {
			return err
		}
	}
	u, errOut := ui.New(stdout), ui.New(stderr)
	failed := false
	for _, dir := range dirs {
		file := filepath.Join(dir, "birdcp", "SKILL.md")
		done, err := installSkill(file, *force)
		if err != nil {
			failed = true
			printError(errOut, fmt.Errorf("%s: %w", shortDir(file), err))
			continue
		}
		u.OK(done + "  " + u.Dim(shortDir(file)))
	}
	if failed {
		return errFailed
	}
	return nil
}

// skillDirs are the directories where agents look for the user's skills: the
// one of the Agent Skills standard, and the one of Claude Code when it is used.
func skillDirs() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dirs := []string{filepath.Join(home, ".agents", "skills")}
	if info, err := os.Stat(filepath.Join(home, ".claude")); err == nil && info.IsDir() {
		dirs = append(dirs, filepath.Join(home, ".claude", "skills"))
	}
	return dirs, nil
}

// installSkill never replaces a different text unless force is set: the user
// may have changed it.
func installSkill(file string, force bool) (string, error) {
	done := "Skill installed"
	switch current, err := os.ReadFile(file); {
	case err == nil && string(current) == skills.Birdcp:
		return "Skill already up to date", nil
	case err == nil && !force:
		return "", errors.New("another version or your changes are there: run `birdcp skill install -f` to replace it")
	case err == nil:
		done = "Skill replaced"
	case !errors.Is(err, fs.ErrNotExist):
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return "", err
	}
	return done, os.WriteFile(file, []byte(skills.Birdcp), 0o600)
}
