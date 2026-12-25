package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// fileList is the name of every file and folder on the computer, packed tightly because
// there can be millions. Everything has a number, and knows the number of its folder.
type fileList struct {
	when       time.Time
	unreadable int
	names      []byte   // all the names, one after another
	starts     []uint32 // where each name starts, and one more for the end
	parents    []uint32 // a drive is its own folder
	flags      []byte

	// The same names made simple for comparing, with a zero after each.
	plain       []byte
	plainStarts []uint32
}

const (
	isDir  = 1 << iota // it's a folder
	isDull             // it's part of the system or an app, so it goes lower in the results
)

// scanWorkers is how many folders to read at once. Most of the time goes to waiting.
const scanWorkers = 64

// scanFiles lists everything under the roots. Folders in skip aren't looked into.
func scanFiles(ctx context.Context, roots []string, skip map[string]bool, seen *atomic.Int64) (*fileList, error) {
	l := &fileList{when: time.Now()}
	type folder struct {
		path string
		id   uint32
	}
	var lock sync.Mutex
	more := sync.NewCond(&lock)
	var waiting []folder
	busy := 0
	for _, root := range roots {
		if addDrive(ctx, l, root, seen) {
			continue
		}
		waiting = append(waiting, folder{root, l.add(root, uint32(len(l.parents)), isDir)})
	}
	stop := context.AfterFunc(ctx, func() {
		lock.Lock()
		waiting = nil
		lock.Unlock()
		more.Broadcast()
	})
	defer stop()
	var wait sync.WaitGroup
	for range scanWorkers {
		wait.Go(func() {
			lock.Lock()
			defer lock.Unlock()
			for {
				for len(waiting) == 0 && busy > 0 {
					more.Wait()
				}
				if len(waiting) == 0 || ctx.Err() != nil {
					more.Broadcast()
					return
				}
				f := waiting[len(waiting)-1]
				waiting = waiting[:len(waiting)-1]
				busy++
				lock.Unlock()
				entries, err := readFolder(f.path)
				lock.Lock()
				busy--
				if err != nil && !errors.Is(err, fs.ErrNotExist) {
					l.unreadable++
				}
				for _, e := range entries {
					flags := byte(0)
					if e.IsDir() {
						flags = isDir
					}
					id := l.add(e.Name(), f.id, flags)
					if e.IsDir() {
						if path := filepath.Join(f.path, e.Name()); !skip[path] {
							waiting = append(waiting, folder{path, id})
						}
					}
				}
				seen.Store(int64(len(l.parents)))
				more.Broadcast()
			}
		})
	}
	wait.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.finish()
	return l, nil
}

func readFolder(path string) ([]fs.DirEntry, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if onlyOnline(file) {
		return nil, nil
	}
	return file.ReadDir(-1)
}

// dullFolders hold parts of the system and of apps.
var dullFolders = []string{"library", "appdata", "node_modules", "site-packages", "pkg", "system", "private", "usr", "bin", "sbin", "etc", "var", "opt", "lib", "lib64",
	"snap", "windows", "program files", "program files (x86)", "programdata", "$recycle.bin", "__pycache__"}

func (l *fileList) add(name string, parent uint32, flags byte) uint32 {
	id := uint32(len(l.parents))
	if parent < id { // everything in a dull folder is dull, and in a Mac app
		inside := strings.ToLower(l.name(parent))
		if l.flags[parent]&isDull != 0 || strings.HasSuffix(inside, ".app") {
			flags |= isDull
		}
	}
	if strings.HasPrefix(name, ".") || flags&isDir != 0 && slices.Contains(dullFolders, strings.ToLower(name)) {
		flags |= isDull
	}
	if id == 0 {
		l.starts = append(l.starts, 0)
	}
	l.names = append(l.names, name...)
	l.starts = append(l.starts, uint32(len(l.names)))
	l.parents = append(l.parents, parent)
	l.flags = append(l.flags, flags)
	return id
}

func (l *fileList) name(id uint32) string { return string(l.names[l.starts[id]:l.starts[id+1]]) }

func (l *fileList) path(id uint32) string {
	parts := []string{l.name(id)}
	for l.parents[id] != id {
		id = l.parents[id]
		parts = append(parts, l.name(id))
	}
	slices.Reverse(parts)
	return filepath.Join(parts...)
}

// plainText ignores capitals, and the two ways to write an accent. Macs mix them.
func plainText(text string) string { return strings.ToLower(norm.NFC.String(text)) }

func (l *fileList) finish() {
	l.plain = make([]byte, 0, len(l.names)+len(l.parents))
	l.plainStarts = make([]uint32, 0, len(l.starts))
	for id := range l.parents {
		l.plainStarts = append(l.plainStarts, uint32(len(l.plain)))
		name := l.names[l.starts[id]:l.starts[id+1]]
		if ascii(name) {
			for _, c := range name {
				if 'A' <= c && c <= 'Z' {
					c += 'a' - 'A'
				}
				l.plain = append(l.plain, c)
			}
		} else {
			l.plain = append(l.plain, plainText(string(name))...)
		}
		l.plain = append(l.plain, 0)
	}
	l.plainStarts = append(l.plainStarts, uint32(len(l.plain)))
}

func ascii(text []byte) bool {
	for _, c := range text {
		if c >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func (l *fileList) plainName(id uint32) []byte {
	return l.plain[l.plainStarts[id] : l.plainStarts[id+1]-1]
}

// searchWord is one word to look for. With * or ? it has to fit the whole name.
type searchWord struct {
	text    []byte
	pattern bool
	longest []byte // the longest part without * or ?, to find candidates by
}

func searchWords(query string) []searchWord {
	var words []searchWord
	// A slash works like a space, because words can also match the folder.
	for _, text := range strings.FieldsFunc(plainText(query), func(r rune) bool { return unicode.IsSpace(r) || r == '/' || r == '\\' }) {
		w := searchWord{text: []byte(text), pattern: strings.ContainsAny(text, "*?")}
		for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == '*' || r == '?' }) {
			if len(part) > len(w.longest) {
				w.longest = []byte(part)
			}
		}
		words = append(words, w)
	}
	return words
}

func (w searchWord) fits(name []byte) bool {
	if !w.pattern {
		return bytes.Contains(name, w.text)
	}
	return fitsPattern(w.text, name)
}

// fitsPattern compares a whole name, where * is anything and ? is one letter.
func fitsPattern(pattern, name []byte) bool {
	p, n, star, from := 0, 0, -1, 0
	for n < len(name) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			star, from = p, n
			p++
		case p < len(pattern) && pattern[p] == '?':
			_, size := utf8.DecodeRune(name[n:])
			p, n = p+1, n+size
		case p < len(pattern) && pattern[p] == name[n]:
			p, n = p+1, n+1
		case star >= 0: // let the last * take one more
			from++
			p, n = star+1, from
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

// find returns the best matches and how many there are in all. Every word has to be in
// the name or in the folders around it, and at least one in the name.
func (l *fileList) find(query string, most int) (best []uint32, total int) {
	words := searchWords(query)
	type match struct{ score, id uint32 }
	var kept []match
	worst := ^uint32(0)
	order := func(a, b match) int {
		if a.score != b.score {
			return int(int64(a.score) - int64(b.score))
		}
		return int(int64(a.id) - int64(b.id))
	}
	trim := func() {
		slices.SortFunc(kept, order)
		if len(kept) > most {
			kept = kept[:most]
			worst = kept[most-1].score
		}
	}
	check := func(at int, id uint32) {
		name := l.plainName(id)
		if l.parents[id] == id || !words[at].fits(name) {
			return
		}
		for i, w := range words {
			if i == at {
				continue
			}
			inName := w.fits(name)
			if inName && i < at {
				return // already found by that word
			}
			if !inName && !l.folderFits(id, w) {
				return
			}
		}
		total++
		if score := l.score(id, name, words); score <= worst {
			if kept = append(kept, match{score, id}); len(kept) >= 4*most {
				trim()
			}
		}
	}
	for at, w := range words {
		if len(w.longest) == 0 {
			for id := range l.parents {
				check(at, uint32(id))
			}
			continue
		}
		id := uint32(0)
		for from := 0; from < len(l.plain); {
			i := bytes.Index(l.plain[from:], w.longest)
			if i < 0 {
				break
			}
			for uint32(from+i) >= l.plainStarts[id+1] {
				id++
			}
			check(at, id)
			from = int(l.plainStarts[id+1])
		}
	}
	trim()
	for _, m := range kept {
		best = append(best, m.id)
	}
	return best, total
}

func (l *fileList) folderFits(id uint32, w searchWord) bool {
	for l.parents[id] != id {
		// Where the search starts is around everything, so it says nothing.
		if id = l.parents[id]; l.parents[id] != id && w.fits(l.plainName(id)) {
			return true
		}
	}
	return false
}

// score is lower for better matches: the whole name, then its start, then the start of a
// word in it. Parts of the system come after everything else, and short names come first.
func (l *fileList) score(id uint32, name []byte, words []searchWord) uint32 {
	rank := uint32(3)
	first := words[0].text
	whole := bytes.Join(func() (all [][]byte) {
		for _, w := range words {
			all = append(all, w.text)
		}
		return all
	}(), []byte(" "))
	at := bytes.Index(name, first)
	switch {
	case bytes.Equal(name, whole) || bytes.HasPrefix(name, whole) && bytes.LastIndexByte(name, '.') == len(whole):
		rank = 0
	case at == 0:
		rank = 1
	case at > 0 && !isLetter(name[at-1]):
		rank = 2
	}
	if l.flags[id]&isDull != 0 {
		rank += 4
	}
	return rank<<16 | uint32(min(len(name), 1<<16-1))
}

func isLetter(c byte) bool {
	return c >= utf8.RuneSelf || 'a' <= c && c <= 'z' || '0' <= c && c <= '9'
}

// listMark starts the saved file. A new layout needs a new one.
const listMark = "sef files 1\n"

func (l *fileList) save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Only for this person: the names of files say a lot.
	file, err := os.CreateTemp(filepath.Dir(path), "files-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	out := bufio.NewWriterSize(file, 1<<20)
	out.WriteString(listMark)
	for _, part := range []any{l.when.Unix(), uint64(l.unreadable), uint64(len(l.parents)), uint64(len(l.names)), l.starts, l.parents, l.flags, l.names} {
		if err == nil && binary.Size(part) > 0 {
			err = binary.Write(out, binary.LittleEndian, part)
		}
	}
	if err = errors.Join(err, out.Flush(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

var errBadList = errors.New("the saved list of files is damaged")

func loadFiles(path string) (*fileList, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	in := bufio.NewReaderSize(file, 1<<20)
	mark := make([]byte, len(listMark))
	if _, err := io.ReadFull(in, mark); err != nil || string(mark) != listMark {
		return nil, errBadList
	}
	var head struct {
		When                      int64
		Unreadable, Count, Length uint64
	}
	if err := binary.Read(in, binary.LittleEndian, &head); err != nil {
		return nil, errBadList
	}
	// The sizes have to add up before trusting them with memory.
	if head.Count == 0 || head.Count > 1<<31 || head.Length > 1<<32-1 ||
		uint64(info.Size()) != uint64(len(listMark))+32+4*(head.Count+1)+4*head.Count+head.Count+head.Length {
		return nil, errBadList
	}
	l := &fileList{when: time.Unix(head.When, 0), unreadable: int(head.Unreadable), names: make([]byte, head.Length),
		starts: make([]uint32, head.Count+1), parents: make([]uint32, head.Count), flags: make([]byte, head.Count)}
	for _, part := range []any{l.starts, l.parents, l.flags, l.names} {
		if binary.Size(part) == 0 {
			continue
		}
		if err := binary.Read(in, binary.LittleEndian, part); err != nil {
			return nil, errBadList
		}
	}
	for id := range l.parents {
		if l.parents[id] > uint32(id) || l.starts[id] > l.starts[id+1] {
			return nil, errBadList
		}
	}
	if l.starts[0] != 0 || uint64(l.starts[head.Count]) != head.Length {
		return nil, errBadList
	}
	l.finish()
	return l, nil
}
