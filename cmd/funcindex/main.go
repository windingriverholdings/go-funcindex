// Command funcindex prints a tab-separated index of the functions, methods
// and types of a Go module, marking which ones a test ran.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/windingriverholdings/go-funcindex/internal/index"
)

// readBuildInfo is a variable so a test can supply build information that a
// test binary never has.
var readBuildInfo = debug.ReadBuildInfo

func main() {
	err := run(context.Background(), os.Args[1:], os.Stdout)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "funcindex:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("funcindex", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: funcindex -profile cover.out [-visibility all] [-promotable] [module-dir]")
		fmt.Fprintln(fs.Output(), "       funcindex -version")
		fs.PrintDefaults()
	}
	profile := fs.String("profile", "", "coverage profile written by go test -coverprofile (required)")
	visibility := fs.String("visibility", "default", `"default" omits unexported (priv) rows; "all" includes them`)
	promotable := fs.Bool("promotable", false, "keep only tested int and priv functions whose signature names no internal or unexported type; implies -visibility all")
	showVersion := fs.Bool("version", false, "print the installed version and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		_, err := fmt.Fprintln(stdout, version())
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("got %d directories, want at most one; pass the module directory once", fs.NArg())
	}
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	if *visibility != "default" && *visibility != "all" {
		return fmt.Errorf("unknown -visibility %q; use \"default\" or \"all\"", *visibility)
	}
	if *profile == "" {
		return errors.New("-profile is required; run go test -coverpkg=./... -coverprofile=cover.out ./... first, then pass cover.out")
	}
	f, err := os.Open(*profile)
	if err != nil {
		return fmt.Errorf("opening coverage profile: %w", err)
	}
	defer f.Close()
	prof, err := index.ParseProfile(f)
	if err != nil {
		return fmt.Errorf("%s: %w", *profile, err)
	}
	rows, err := index.Build(ctx, dir, prof, index.Options{All: *visibility == "all", Promotable: *promotable})
	if err != nil {
		return err
	}
	return index.Write(stdout, rows)
}

// version reports the module version stamped into the binary: a tag for
// "go install", a pseudo-version for a build inside a git checkout. When Go
// stamps none (for example -buildvcs=false), it reads "(devel)", not an
// empty line.
func version() string {
	info, ok := readBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(devel)"
	}
	return info.Main.Version
}
