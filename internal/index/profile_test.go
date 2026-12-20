package index

import (
	"go/ast"
	"strings"
	"testing"
)

func TestParseProfileTested(t *testing.T) {
	prof, err := ParseProfile(strings.NewReader("mode: set\n" +
		"m/p/a.go:10.2,12.3 1 1\n" +
		"m/p/a.go:20.2,22.3 1 0\n" +
		"m/p/a.go:30.2,31.3 1 0\n" +
		"m/p/a.go:32.2,34.3 1 2\n"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		file       string
		start, end int
		want       bool
	}{
		{"block ran", "m/p/a.go", 9, 13, true},
		{"block never ran", "m/p/a.go", 19, 23, false},
		{"one of two blocks ran", "m/p/a.go", 29, 35, true},
		{"block outside the function", "m/p/a.go", 1, 5, false},
		{"function straddling a block", "m/p/a.go", 11, 13, false},
		{"other file", "m/p/b.go", 1, 100, false},
	}
	for _, tc := range tests {
		if got := prof.Tested(tc.file, tc.start, tc.end); got != tc.want {
			t.Errorf("%s: Tested(%q, %d, %d) = %v, want %v", tc.name, tc.file, tc.start, tc.end, got, tc.want)
		}
	}
}

func TestParseProfileRefusesBadInput(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty", "", "empty"},
		{"no mode line", "m/p/a.go:1.1,2.2 1 1\n", "mode:"},
		{"no range", "mode: set\nm/p/a.go:oops 1 1\n", "line 2"},
		{"non-numeric count", "mode: set\nm/p/a.go:1.1,2.2 1 x\n", "non-numeric"},
		{"missing fields", "mode: set\nm/p/a.go:1.1,2.2\n", "line 2"},
		{"no colon", "mode: set\nnothing here\n", "line 2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseProfile(strings.NewReader(tc.in))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestFirstSentence(t *testing.T) {
	group := func(s string) *ast.CommentGroup {
		return &ast.CommentGroup{List: []*ast.Comment{{Text: "// " + s}}}
	}
	tests := []struct {
		name string
		in   *ast.CommentGroup
		want string
	}{
		{"no doc", nil, "-"},
		{"cuts at the first sentence", group("One. Two."), "One."},
		{"a decimal point is not a sentence end", group("Rounds 2.5 up."), "Rounds 2.5 up."},
		{"cut at 160 characters", group(strings.Repeat("a", 200)), strings.Repeat("a", 160)},
	}
	for _, tc := range tests {
		if got := firstSentence(tc.in); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
