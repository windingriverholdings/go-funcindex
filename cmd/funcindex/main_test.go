package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

const (
	fixtureDir  = "../../testdata/fixture"
	profilePath = "../../testdata/fixture.cover"
)

func runFixture(t *testing.T, extra ...string) string {
	t.Helper()
	args := append([]string{"-profile", profilePath}, extra...)
	args = append(args, fixtureDir)
	var out bytes.Buffer
	if err := run(context.Background(), args, &out); err != nil {
		t.Fatalf("run %v: %v", args, err)
	}
	return out.String()
}

func golden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../testdata/golden", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOutputMatchesGolden(t *testing.T) {
	tests := []struct {
		name   string
		flags  []string
		golden string
	}{
		{"default omits priv rows", nil, "default.tsv"},
		{"visibility all includes priv rows", []string{"-visibility", "all"}, "all.tsv"},
		{"promotable keeps tested rows with no internal or unexported type", []string{"-promotable"}, "promotable.tsv"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, want := runFixture(t, tc.flags...), golden(t, tc.golden)
			if got != want {
				t.Errorf("output differs from %s\n--- got ---\n%s\n--- want ---\n%s", tc.golden, got, want)
			}
		})
	}
}

func TestTestedColumnShowsBothValues(t *testing.T) {
	var yes, no int
	for _, line := range strings.Split(runFixture(t), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 9 || f[1] != "func" {
			continue
		}
		switch f[4] {
		case "yes":
			yes++
		case "no":
			no++
		default:
			t.Errorf("tested = %q for %s, want yes or no", f[4], f[0])
		}
	}
	if yes == 0 || no == 0 {
		t.Errorf("want both values, got yes=%d no=%d", yes, no)
	}
}

func TestTwoRunsAreByteIdentical(t *testing.T) {
	for _, flags := range [][]string{nil, {"-visibility", "all"}, {"-promotable"}} {
		first, second := runFixture(t, flags...), runFixture(t, flags...)
		if first != second {
			t.Errorf("flags %v: two runs differ", flags)
		}
	}
}

func TestRowsAreSortedAndHaveNineColumns(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(runFixture(t, "-visibility", "all"), "\n"), "\n")
	var prev string
	for i, line := range lines {
		if n := len(strings.Split(line, "\t")); n != 9 {
			t.Errorf("line %d has %d columns, want 9: %q", i, n, line)
		}
		id := strings.SplitN(line, "\t", 2)[0]
		if i > 1 && id < prev {
			t.Errorf("line %d: %q sorts before %q", i, id, prev)
		}
		prev = id
	}
}

func TestRunRefusesBadInput(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing profile flag", []string{fixtureDir}, "-profile"},
		{"unreadable profile", []string{"-profile", "no-such-file", fixtureDir}, "no-such-file"},
		{"unknown visibility", []string{"-profile", profilePath, "-visibility", "some", fixtureDir}, "some"},
		{"directory without a module", []string{"-profile", profilePath, "../../testdata/golden"}, "go list"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := run(context.Background(), tc.args, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestRunRefusesProfileFromAnotherModule(t *testing.T) {
	b, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	other := strings.ReplaceAll(string(b), "example.com/fixture/", "example.com/elsewhere/")
	path := filepath.Join(t.TempDir(), "other.cover")
	if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = run(context.Background(), []string{"-profile", path, fixtureDir}, &out)
	if err == nil {
		t.Fatalf("run succeeded with a profile for another module; output:\n%s", out.String())
	}
	for _, want := range []string{"example.com/fixture", "regenerate"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want it to mention %q", err, want)
		}
	}
	if out.Len() != 0 {
		t.Errorf("wrote %d bytes of output before failing, want none", out.Len())
	}
}

func TestVersionFlag(t *testing.T) {
	tests := []struct {
		name string
		info func() (*debug.BuildInfo, bool)
		want string
	}{
		{"released module", func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}}, true
		}, "v1.2.3\n"},
		{"devel version stamped", func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true
		}, "(devel)\n"},
		{"empty version", func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{}, true
		}, "(devel)\n"},
		{"build info unavailable", func() (*debug.BuildInfo, bool) { return nil, false }, "(devel)\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			old := readBuildInfo
			readBuildInfo = tc.info
			t.Cleanup(func() { readBuildInfo = old })
			var out bytes.Buffer
			if err := run(context.Background(), []string{"-version"}, &out); err != nil {
				t.Fatalf("run -version without -profile: %v", err)
			}
			if got := out.String(); got != tc.want {
				t.Errorf("output = %q, want %q", got, tc.want)
			}
		})
	}
}
