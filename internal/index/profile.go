package index

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// block is one coverage block from a Go coverage profile.
type block struct {
	startLine, endLine int
	count              int
}

// Profile holds the blocks of a Go coverage profile, keyed by the
// import-path-based file name the profile uses (module/pkg/file.go).
type Profile struct {
	blocks map[string][]block
}

// ParseProfile reads a profile written by go test -coverprofile, in any
// mode. It fails on a malformed line instead of skipping it, because a
// skipped line would silently turn a tested function into an untested one.
func ParseProfile(r io.Reader) (*Profile, error) {
	p := &Profile{blocks: map[string][]block{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if n == 1 {
			if !strings.HasPrefix(line, "mode: ") {
				return nil, fmt.Errorf("coverage profile line 1 is %q, want a line starting with \"mode: \"; pass a file written by go test -coverprofile", line)
			}
			continue
		}
		file, b, err := parseBlock(line)
		if err != nil {
			return nil, fmt.Errorf("coverage profile line %d: %w", n, err)
		}
		p.blocks[file] = append(p.blocks[file], b)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading coverage profile: %w", err)
	}
	if n == 0 {
		return nil, fmt.Errorf("coverage profile is empty; pass a file written by go test -coverprofile")
	}
	return p, nil
}

// parseBlock parses "file:startLine.startCol,endLine.endCol numStmts count".
func parseBlock(line string) (string, block, error) {
	colon := strings.LastIndex(line, ":")
	fields := strings.Fields(line[colon+1:])
	if colon < 0 || len(fields) != 3 {
		return "", block{}, fmt.Errorf("%q is not file:start,end numStmts count", line)
	}
	start, end, ok := strings.Cut(fields[0], ",")
	if !ok {
		return "", block{}, fmt.Errorf("%q has no start,end range", line)
	}
	sl, err1 := lineOf(start)
	el, err2 := lineOf(end)
	count, err3 := strconv.Atoi(fields[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return "", block{}, fmt.Errorf("%q has a non-numeric position or count", line)
	}
	return line[:colon], block{startLine: sl, endLine: el, count: count}, nil
}

func lineOf(pos string) (int, error) {
	line, _, _ := strings.Cut(pos, ".")
	return strconv.Atoi(line)
}

func (p *Profile) hasFile(file string) bool {
	_, ok := p.blocks[file]
	return ok
}

// Tested reports whether any block inside lines [start, end] of file ran.
// A function is tested when some test entered it, which says nothing about
// whether a test checked its result.
func (p *Profile) Tested(file string, start, end int) bool {
	for _, b := range p.blocks[file] {
		if b.count > 0 && b.startLine >= start && b.endLine <= end {
			return true
		}
	}
	return false
}
