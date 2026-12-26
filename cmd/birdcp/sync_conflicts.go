package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/paolomainardi/birdcp/internal/syncing"
	"github.com/paolomainardi/birdcp/internal/ui"
)

// lookForConflicts is how long the list may look at the names in a folder.
const lookForConflicts = 2 * time.Second

// countConflicts adds the conflicts to the rows of the list.
func countConflicts(ctx context.Context, st syncing.State, rows []syncing.Status) {
	ctx, cancel := context.WithTimeout(ctx, lookForConflicts)
	defer cancel()
	var wg sync.WaitGroup
	for _, f := range st.Folders {
		wg.Go(func() {
			n, err := syncing.CountConflicts(ctx, f)
			partial := err != nil && !errors.Is(err, os.ErrNotExist) // the row says when the folder is away
			for i := range rows {
				if rows[i].ID != f.ID {
					continue
				}
				rows[i].Conflicts, rows[i].ConflictsPartial = n, partial
				if n > 0 || partial {
					rows[i].ConflictsFix = "run `birdcp sync conflicts " + syncing.Quote(f.Path) + "`"
				}
			}
		})
	}
	wg.Wait()
}

func printConflictCount(u *ui.UI, r syncing.Status) {
	switch {
	case r.ConflictsPartial && r.Conflicts == 0:
		u.Line("    ", u.Dim("not every file was looked at for conflicts"))
	case r.ConflictsPartial:
		u.Line("    ", u.Yellow("at least "+count(r.Conflicts, "file")+" changed on both devices"))
	case r.Conflicts > 0:
		u.Line("    ", u.Yellow(count(r.Conflicts, "file")+" changed on both devices"))
	default:
		return
	}
	u.Hint(r.ConflictsFix)
}

type conflictJSON struct {
	File   string `json:"file"`
	Folder string `json:"folder"`
	// Current is the version in use, or null when the file was deleted.
	Current *syncing.Copy  `json:"current"`
	Others  []syncing.Copy `json:"others"`
	Fix     string         `json:"fix"`
}

func runSyncConflicts(ctx context.Context, store *syncing.Store, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("sync conflicts [-json] [folder]", stderr)
	asJSON := conflictsFlags(fs)
	args, err := parseMixed(fs, args)
	if err != nil {
		return err
	}
	if len(args) > 1 {
		fs.Usage()
		return errUsage
	}
	st, err := store.Load()
	if err != nil {
		return err
	}
	folders, below := st.Folders, "."
	if len(args) == 1 {
		f, name, ok := st.Locate(args[0])
		if !ok {
			if f, err = st.Lookup(args[0]); err != nil {
				return err
			}
			name = "."
		}
		folders, below = []syncing.Folder{f}, name
	}
	var list []syncing.Conflict
	failed := false
	for _, f := range folders {
		found, err := syncing.Conflicts(ctx, f)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			failed = true
			printError(ui.New(stderr), errors.New(ui.Clean(err.Error())))
		}
		list = append(list, slices.DeleteFunc(found, func(c syncing.Conflict) bool {
			return below != "." && c.Name != below && !strings.HasPrefix(c.Name, below+"/")
		})...)
	}
	if *asJSON {
		err = printConflictsJSON(stdout, list)
	} else {
		printConflicts(ui.New(stdout), list, failed)
	}
	if err == nil && failed {
		return errFailed
	}
	return err
}

func conflictsFlags(fs *flag.FlagSet) *bool {
	return fs.Bool("json", false, "print the conflicts as JSON, for scripts and agents")
}

func printConflictsJSON(w io.Writer, list []syncing.Conflict) error {
	out := struct {
		Conflicts []conflictJSON `json:"conflicts"`
		// More is how many files the list leaves out.
		More int `json:"more"`
	}{Conflicts: []conflictJSON{}, More: max(0, len(list)-maxKeptJSON)}
	for _, c := range list[:min(len(list), maxKeptJSON)] {
		file := c.Path()
		if len(c.Others) > 1 {
			file = c.Others[0].File // each one is a choice of its own
		}
		out.Conflicts = append(out.Conflicts, conflictJSON{
			File: c.Path(), Folder: c.Folder.Path, Current: c.Current, Others: c.Others,
			Fix: "ask the user to keep current, other or both, then run `birdcp sync resolve -keep <which> " + syncing.Quote(file) + "`",
		})
	}
	return printJSON(w, out)
}

func printConflicts(u *ui.UI, list []syncing.Conflict, failed bool) {
	if len(list) == 0 {
		if !failed {
			u.Line("No conflicts.")
		}
		return
	}
	for _, c := range list[:min(len(list), maxKept)] {
		printConflict(u, c)
	}
	if more := len(list) - maxKept; more > 0 {
		u.Line(u.Dim(fmt.Sprintf("and %d more. `birdcp sync conflicts <folder>` shows only the ones in a folder", more)))
	}
	u.Hint("run `birdcp sync resolve <file>` to choose what to keep")
}

// printConflict numbers the versions as the question of resolve does.
func printConflict(u *ui.UI, c syncing.Conflict) {
	u.Line(u.Bold(ui.Clean(shortDir(c.Path()))))
	about := "deleted"
	if c.Current != nil {
		about = strings.TrimSpace(aboutCopy(*c.Current))
	}
	u.Line("  1  in use  ", about)
	for i, o := range c.Others {
		u.Line(fmt.Sprintf("%3d  other   ", i+2), aboutCopy(o), "  ", u.Dim(ui.Clean(filepath.Base(o.File))))
	}
}

func aboutCopy(c syncing.Copy) string {
	if c.IsDir() {
		return "a folder with the same name"
	}
	return "saved " + when(c.Saved) + "  " + ui.Pad(ui.Size(c.Size), 8)
}

func keepFlag(fs *flag.FlagSet) *string {
	return fs.String("keep", "", "`which` version stays: current (the one in use), other or both")
}

func runSyncResolve(ctx context.Context, store *syncing.Store, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := newFlags("sync resolve [-keep <which>] <file>", stderr)
	keep := keepFlag(fs)
	args, err := parseMixed(fs, args)
	if err != nil {
		return err
	}
	if len(args) != 1 || *keep != "" && !slices.Contains(keepChoices, *keep) {
		fs.Usage()
		return errUsage
	}
	st, err := store.Load()
	if err != nil {
		return err
	}
	folder, name, ok := st.Locate(args[0])
	if !ok {
		return fmt.Errorf("%s is not in a synced folder: run `birdcp sync conflicts` to see the files", ui.Clean(args[0]))
	}
	c, more, err := syncing.ConflictAt(folder, name)
	if err != nil {
		return err
	}
	if len(c.Others) == 0 {
		return fmt.Errorf("%s has no conflict: run `birdcp sync conflicts` to see the files that do", ui.Clean(shortDir(filepath.Join(folder.Path, name))))
	}
	out, errOut := ui.New(stdout), ui.New(stderr)
	quoted := ui.Clean(syncing.Quote(filepath.Join(folder.Path, filepath.FromSlash(name))))
	switch {
	case *keep == "" && (!isTerminal(stdin) || !out.Live):
		printConflict(errOut, c)
		printError(errOut, fmt.Errorf("say what to keep, current, other or both: run `birdcp sync resolve -keep <which> %s`", quoted))
		return errUsage
	case *keep == "":
		printConflict(out, c)
		if *keep, err = chooseCopy(ctx, out, bufio.NewReader(stdin), c); err != nil || *keep == "" {
			return err
		}
	case *keep == "other" && len(c.Others) > 1:
		printConflict(errOut, c)
		printError(errOut, fmt.Errorf("there are %d others, so name the one to keep: run `birdcp sync resolve -keep other %s`", len(c.Others), ui.Clean(syncing.Quote(c.Others[0].File))))
		return errUsage
	}
	if err := resolve(ctx, store, c, *keep, out); err != nil {
		return errors.New(ui.Clean(err.Error()))
	}
	if more > 0 {
		out.Line("It has " + count(more, "more version") + " to choose from.")
		out.Hint("run `birdcp sync resolve " + ui.Clean(syncing.Quote(c.Path())) + "`")
	}
	return nil
}

var keepChoices = []string{"current", "other", "both"}

// resolve ends a conflict. keep is one of the choices, or the number of a
// version when there are several.
func resolve(ctx context.Context, store *syncing.Store, c syncing.Conflict, keep string, out *ui.UI) error {
	file := out.Bold(ui.Clean(shortDir(c.Path())))
	if keep == "both" {
		files, err := store.KeepAll(ctx, c)
		if err == nil {
			out.OK("Kept every version of " + file)
		}
		for _, f := range files {
			out.Line("  ", ui.Clean(shortDir(f)))
		}
		return err
	}
	i := -1
	if n, err := strconv.Atoi(keep); err == nil {
		i = n - 2 // 1 is the version in use
	} else if keep == "other" {
		i = 0
	}
	undo, err := store.KeepOne(ctx, c, i)
	switch {
	case err != nil: // some versions can have moved already
	case i >= 0:
		out.OK(file + " is now the version saved on " + when(c.Others[i].Saved))
	case c.Current == nil:
		out.OK(file + " stays deleted")
	default:
		out.OK(file + " stays as it is")
	}
	for _, u := range undo {
		out.Hint("the version you did not keep is an old version now. To bring it back, run `birdcp sync restore -version " + u.Version + " " + ui.Clean(syncing.Quote(u.File)) + "`")
	}
	return err
}

// chooseCopy asks what to keep: a number, "both", or "" for nothing now.
func chooseCopy(ctx context.Context, out *ui.UI, in *bufio.Reader, c syncing.Conflict) (string, error) {
	others := len(c.Others)
	out.Line()
	out.Line(out.Dim("The choice counts " + reach(c.Folder) + ". What you do not keep becomes an old version, which can come back."))
	numbers, all := "1, 2", "both"
	if others > 1 {
		numbers, all = "1 to "+strconv.Itoa(others+1), "all"
	}
	question := "Which one do you keep? [" + numbers + ", " + all + ", n = decide later] "
	for {
		answer, err := prompt(ctx, out, in, question)
		if err != nil {
			return "", err
		}
		switch strings.ToLower(answer) {
		case "n", "no", "none":
			out.Line("Nothing changed.")
			return "", nil
		case "both", "all":
			return "both", nil
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= others+1 {
			return strconv.Itoa(n), nil
		}
		out.Warn("Write one number from the list, " + all + " or n.")
	}
}

// completeConflicts offers the files with a conflict.
func completeConflicts(st syncing.State) []string {
	ctx, cancel := context.WithTimeout(context.Background(), lookForConflicts)
	defer cancel()
	var out []string
	for _, f := range st.Folders {
		list, _ := syncing.Conflicts(ctx, f)
		for _, c := range list {
			if len(out) < maxKept && c.Path() == ui.Clean(c.Path()) { // the shell scripts read lines
				out = append(out, c.Path()+"\tchanged on both devices")
			}
		}
	}
	return out
}
