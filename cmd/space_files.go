package cmd

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/ui"
)

// smallestFile keeps --old and --duplicates to files worth the trouble.
const smallestFile = 1_000_000

// personalFiles lists every file worth looking at in root, leaving out ones that
// belong to apps.
func personalFiles(ctx context.Context, home, root string) (*scanner, error) {
	s := newScanner(ctx, home)
	if !s.isYours(root) {
		return nil, fmt.Errorf("files in %s belong to apps, so sef won't pick through them", root)
	}
	s.filesOnly = true
	if _, err := s.look(root, true); err != nil {
		return nil, err
	}
	bySize(s.files)
	return s, ctx.Err()
}

// oldFiles picks the files nobody has changed since cutoff.
func oldFiles(files []spaceItem, cutoff time.Time) []spaceItem {
	var old []spaceItem
	for _, f := range files {
		if f.changed.Before(cutoff) {
			old = append(old, f)
		}
	}
	return old
}

// printFiles lists files, with numbers to pick them by if numbered is set.
func printFiles(out io.Writer, files []spaceItem, home string, numbered bool) {
	for i, f := range files {
		number := ""
		if numbered {
			number = fmt.Sprintf("%4d.", i+1)
		}
		fmt.Fprintf(out, "%s%10s  %s, changed %s\n", number, ui.Size(f.size), shortPath(f.path, home), f.changed.Format("Jan 2006"))
	}
}

func printOld(out io.Writer, old []spaceItem, home string, numbered bool) {
	if len(old) == 0 {
		fmt.Fprintln(out, "No big files that haven't changed in a year.")
		return
	}
	fmt.Fprintln(out, "Not changed in over a year")
	top := old[:min(spaceRows, len(old))]
	printFiles(out, top, home, numbered)
	fmt.Fprintf(out, "%s in all, %s.\n", count(len(old), "file"), ui.Size(sumUp("", old).size))
}

// duplicates finds files with exactly the same contents, in groups, with the most
// wasted space first.
func duplicates(ctx context.Context, files []spaceItem) ([][]spaceItem, error) {
	groups := [][]spaceItem{files}
	// Each step is slower than the last, but has fewer files left to look at.
	for _, key := range []func(spaceItem) (string, error){
		func(f spaceItem) (string, error) { return strconv.FormatInt(f.length, 10), nil },
		func(f spaceItem) (string, error) { return fingerprint(ctx, f.path, 64<<10) },
		func(f spaceItem) (string, error) { return fingerprint(ctx, f.path, f.length) },
	} {
		var next [][]spaceItem
		for _, group := range groups {
			same := map[string][]spaceItem{}
			for _, f := range group {
				if k, err := key(f); err == nil { // a file that can't be read can't be compared
					same[k] = append(same[k], f)
				}
			}
			for _, g := range same {
				if g = differentFiles(g); len(g) > 1 {
					next = append(next, g)
				}
			}
		}
		groups = next
	}
	wasted := func(g []spaceItem) int64 { return g[0].size * int64(len(g)-1) }
	for _, g := range groups {
		slices.SortFunc(g, func(a, b spaceItem) int { return strings.Compare(a.path, b.path) })
	}
	slices.SortFunc(groups, func(a, b []spaceItem) int {
		return cmp.Or(cmp.Compare(wasted(b), wasted(a)), strings.Compare(a[0].path, b[0].path))
	})
	return groups, ctx.Err()
}

// differentFiles drops extra names for one file, which take no space of their own.
func differentFiles(files []spaceItem) []spaceItem {
	if len(files) < 2 {
		return files
	}
	var kept []spaceItem
	var infos []os.FileInfo
	for _, f := range files {
		info, err := os.Lstat(f.path)
		if err != nil || slices.ContainsFunc(infos, func(i os.FileInfo) bool { return os.SameFile(i, info) }) {
			continue
		}
		kept, infos = append(kept, f), append(infos, info)
	}
	return kept
}

func fingerprint(ctx context.Context, path string, length int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	_, err = io.CopyN(hash, file, length)
	if errors.Is(err, io.EOF) {
		err = nil // shorter than length
	}
	return string(hash.Sum(nil)), err
}

func printDuplicates(out io.Writer, groups [][]spaceItem, home string, numbered bool) {
	if len(groups) == 0 {
		fmt.Fprintln(out, "No big files have an identical copy.")
		return
	}
	fmt.Fprintln(out, "Identical files")
	n := 0
	for _, g := range groups[:min(spaceRows, len(groups))] {
		fmt.Fprintf(out, "%10s  each, %d copies\n", ui.Size(g[0].size), len(g))
		for _, f := range g {
			n++
			if numbered {
				fmt.Fprintf(out, "%10d. %s\n", n, shortPath(f.path, home))
			} else {
				fmt.Fprintf(out, "            %s\n", shortPath(f.path, home))
			}
		}
	}
	var extra int64
	for _, g := range groups {
		extra += g[0].size * int64(len(g)-1)
	}
	fmt.Fprintf(out, "%s of duplicates in all, up to %s to win back.\n", count(len(groups), "set"), ui.Size(extra))
}

// offerTrash asks which of the numbered files to move, and moves them. Groups are
// identical files, and one of each has to stay.
func offerTrash(ctx context.Context, in *bufio.Reader, out io.Writer, files []spaceItem, groups [][]spaceItem) (moved []spaceItem, err error) {
	if len(files) == 0 {
		return nil, nil
	}
	var picked []spaceItem
	for {
		picked = nil
		for _, i := range pickNumbers(in, out, "\nMove any to the "+trashName+"? Type their numbers, or press Enter for none:", len(files)) {
			picked = append(picked, files[i])
		}
		whole := wholeGroup(picked, groups)
		if whole == "" {
			break
		}
		fmt.Fprintf(out, "That would leave no copy of %s. Keep at least one.\n", whole)
	}
	if len(picked) == 0 {
		fmt.Fprintln(out, "Nothing was moved.")
		return nil, nil
	}
	question := fmt.Sprintf("Move %s (%s) to the %s?", count(len(picked), "file"), ui.Size(sumUp("", picked).size), trashName)
	if !ui.Confirm(in, out, question) {
		fmt.Fprintln(out, "Nothing was moved.")
		return nil, nil
	}
	var errs []error
	for _, f := range picked {
		err := moveToTrash(ctx, f.path)
		if err == nil {
			// Check it is gone instead of trusting the system's answer.
			if _, statErr := os.Lstat(f.path); statErr == nil {
				err = errors.New("it's still there")
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("couldn't move %s: %w", f.path, err))
			continue
		}
		moved = append(moved, f)
	}
	if len(moved) > 0 {
		fmt.Fprintf(out, "Moved %s to the %s. Empty it to get the %s back.\n", count(len(moved), "file"), trashName, ui.Size(sumUp("", moved).size))
	}
	return moved, errors.Join(errs...)
}

// wholeGroup names a file if every copy of it was picked.
func wholeGroup(picked []spaceItem, groups [][]spaceItem) string {
	for _, g := range groups {
		if !slices.ContainsFunc(g, func(f spaceItem) bool {
			return !slices.ContainsFunc(picked, func(p spaceItem) bool { return p.path == f.path })
		}) {
			return g[0].path
		}
	}
	return ""
}

// pickNumbers asks for numbers from 1 to most and returns them counted from 0.
// It asks again after a mistake, and Enter or the end of the input means none.
func pickNumbers(in *bufio.Reader, out io.Writer, question string, most int) []int {
	for {
		fmt.Fprintf(out, "%s ", question)
		answer, err := in.ReadString('\n')
		picked, bad := parseNumbers(answer, most)
		if bad == "" {
			return picked
		}
		if err != nil {
			fmt.Fprintln(out)
			return nil
		}
		fmt.Fprintf(out, "%q isn't a number from 1 to %d. Try something like: 1 3\n", bad, most)
	}
}

// parseNumbers reads "1 3, 5-7". It returns the first part that makes no sense.
func parseNumbers(text string, most int) (picked []int, bad string) {
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" ,\t\r\n", r) }) {
		from, to, isRange := strings.Cut(part, "-")
		if !isRange {
			to = from
		}
		first, err1 := strconv.Atoi(from)
		last, err2 := strconv.Atoi(to)
		if err1 != nil || err2 != nil || first < 1 || last < first || last > most {
			return nil, part
		}
		for n := first; n <= last; n++ {
			if !slices.Contains(picked, n-1) {
				picked = append(picked, n-1)
			}
		}
	}
	return picked, ""
}
