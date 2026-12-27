package core

import (
	"fmt"
	"strconv"
	"strings"
)

// Hunk is one hunk of a unified diff: lines OldStart.. (OldLines of them)
// of the old file became lines NewStart.. (NewLines) of the new file.
type Hunk struct {
	OldStart, OldLines int
	NewStart, NewLines int
	Lines              []DiffLine
}

// LineKind says what a diff does to a line.
type LineKind string

const (
	LineUnchanged LineKind = "unchanged"
	LineAdded     LineKind = "added"
	LineRemoved   LineKind = "removed"
)

// DiffLine is one line of a hunk, with its line numbers in the old and
// new file: 0 where the line is not in that file.
type DiffLine struct {
	Kind      LineKind
	Old, New  int
	Text      string
	NoNewline bool // the file ends here without a newline
}

// FileDiff is the hunks of one file in a unified diff.
type FileDiff struct {
	OldPath, NewPath string // "" when the file was added or deleted
	Hunks            []Hunk
}

// ParseDiff reads a git unified diff (git diff -U<n>). It expects git's default
// "a/" and "b/" path prefixes, so callers must run git diff with
// --src-prefix=a/ --dst-prefix=b/ to override any diff.noprefix or
// diff.mnemonicPrefix setting in the user's git config.
func ParseDiff(patch string) ([]FileDiff, error) {
	var files []FileDiff
	var cur *FileDiff
	var hunk *hunkReader // the hunk last started in this file
	for _, line := range strings.Split(patch, "\n") {
		// Until the hunk is full a line is content, even if it looks like
		// a header: a removed "-- x" is "--- x".
		if hunk != nil && hunk.more() {
			hunk.read(line)
			continue
		}
		switch {
		case hunk != nil && strings.HasPrefix(line, `\`):
			hunk.read(line)
		case strings.HasPrefix(line, "diff --git "):
			files = append(files, FileDiff{})
			hunk = nil
			cur = &files[len(files)-1]
		case cur == nil:
		case strings.HasPrefix(line, "--- "):
			cur.OldPath = diffPath(strings.TrimPrefix(line, "--- "), "a/")
		case strings.HasPrefix(line, "+++ "):
			cur.NewPath = diffPath(strings.TrimPrefix(line, "+++ "), "b/")
		case strings.HasPrefix(line, "rename from "):
			cur.OldPath = unquotePath(strings.TrimPrefix(line, "rename from "))
		case strings.HasPrefix(line, "rename to "):
			cur.NewPath = unquotePath(strings.TrimPrefix(line, "rename to "))
		case strings.HasPrefix(line, "@@ "):
			h, err := parseHunk(line)
			if err != nil {
				return nil, err
			}
			cur.Hunks = append(cur.Hunks, h)
			hunk = &hunkReader{hunk: &cur.Hunks[len(cur.Hunks)-1], old: h.OldStart, new: h.NewStart}
		}
	}
	return files, nil
}

// hunkReader reads the lines of one hunk. old and new are the line
// numbers its next line has in the old and new file.
type hunkReader struct {
	hunk     *Hunk
	old, new int
}

// more reports whether the hunk has lines still to come.
func (r *hunkReader) more() bool {
	return r.old < r.hunk.OldStart+r.hunk.OldLines || r.new < r.hunk.NewStart+r.hunk.NewLines
}

func (r *hunkReader) read(line string) {
	l := DiffLine{Kind: LineUnchanged, Old: r.old, New: r.new}
	switch {
	case strings.HasPrefix(line, `\`): // "\ No newline at end of file", about the line before
		if n := len(r.hunk.Lines); n > 0 {
			r.hunk.Lines[n-1].NoNewline = true
		}
		return
	case strings.HasPrefix(line, "-"):
		l.Kind, l.New = LineRemoved, 0
		r.old++
	case strings.HasPrefix(line, "+"):
		l.Kind, l.Old = LineAdded, 0
		r.new++
	default:
		r.old++
		r.new++
	}
	if line != "" { // unchanged blank lines are "" with diff.suppressBlankEmpty
		l.Text = line[1:]
	}
	r.hunk.Lines = append(r.hunk.Lines, l)
}

// diffPath turns a "---" or "+++" header path into a repository path.
// git ends the path with a tab when it contains a space.
func diffPath(p, prefix string) string {
	p = strings.TrimSuffix(p, "\t")
	if p == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(unquotePath(p), prefix)
}

// unquotePath undoes git's quoting of unusual paths: git writes them in
// double quotes with C-style escapes, such as "sp \303\251.txt" for "sp é.txt".
func unquotePath(p string) string {
	if !strings.HasPrefix(p, `"`) {
		return p
	}
	if u, err := strconv.Unquote(p); err == nil {
		return u
	}
	return p
}

// parseHunk reads "@@ -a,b +c,d @@ ...".
func parseHunk(line string) (Hunk, error) {
	f := strings.Fields(line)
	if len(f) < 3 {
		return Hunk{}, fmt.Errorf("bad hunk header %q", line)
	}
	var h Hunk
	var err error
	if h.OldStart, h.OldLines, err = parseRange(strings.TrimPrefix(f[1], "-")); err != nil {
		return Hunk{}, fmt.Errorf("bad hunk header %q", line)
	}
	if h.NewStart, h.NewLines, err = parseRange(strings.TrimPrefix(f[2], "+")); err != nil {
		return Hunk{}, fmt.Errorf("bad hunk header %q", line)
	}
	return h, nil
}

func parseRange(s string) (int, int, error) {
	start, count, found := strings.Cut(s, ",")
	a, err := strconv.Atoi(start)
	if err != nil {
		return 0, 0, err
	}
	if !found {
		return a, 1, nil
	}
	b, err := strconv.Atoi(count)
	return a, b, err
}

// Commentable reports whether lines start..end of the new file are all
// inside one hunk of the diff, the lines a reviewer can see (R-REV-02).
func (f FileDiff) Commentable(start, end int) bool {
	for _, h := range f.Hunks {
		if h.NewLines > 0 && start >= h.NewStart && end <= h.NewStart+h.NewLines-1 {
			return true
		}
	}
	return false
}

// MapLines follows lines start..end of the old file through the diff to
// the new file. ok is false when any of those lines changed, or the file
// was deleted: the anchor is then outdated, never silently moved
// (R-REV-02).
func (f FileDiff) MapLines(start, end int) (newStart, newEnd int, ok bool) {
	if f.NewPath == "" {
		return 0, 0, false
	}
	shift := 0
	for _, h := range f.Hunks {
		oldEnd := h.OldStart + h.OldLines - 1
		if h.OldLines == 0 {
			// A pure insertion after line OldStart.
			if h.OldStart < start {
				shift += h.NewLines
			} else if h.OldStart < end {
				return 0, 0, false // inserted inside the range
			}
			continue
		}
		switch {
		case oldEnd < start:
			shift += h.NewLines - h.OldLines
		case h.OldStart > end:
		default:
			return 0, 0, false
		}
	}
	return start + shift, end + shift, true
}
