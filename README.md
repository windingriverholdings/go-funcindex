# go-funcindex

Prints an index of the functions, methods and types in a Go module, one
tab-separated line each, and marks which ones a test ran. Use it to check
what already exists, and is already tested, before you write a new function.

It uses only the Go standard library and the `go` command.

## Run it

Run the tests with a coverage profile first, then point the tool at the
module:

    go test -coverpkg=./... -coverprofile=cover.out ./...
    go run github.com/windingriverholdings/go-funcindex/cmd/funcindex -profile cover.out .

The last argument is the module directory and defaults to `.`. Output goes to
standard output. `-profile` is required: without it the tool could not say
which functions are tested, and a guess would look like a fact.

| Flag | Effect |
|------|--------|
| `-profile <file>` | Coverage profile written by `go test -coverprofile`. Required. |
| `-visibility all` | Include unexported (`priv`) rows. The default omits them. |
| `-promotable` | Keep only tested `int` and `priv` functions whose signature names no internal or unexported type. Implies `-visibility all`. |
| `-version` | Print the installed version and exit. `go install ...@vX.Y.Z` prints `vX.Y.Z`. A build inside a git checkout prints the pseudo-version Go stamps, built from the nearest tag, the commit date and the commit (`v0.0.0-...` while the repository has no tags), with `+dirty` for local edits. `(devel)` appears only when Go stamps no version, for example with `-buildvcs=false`. Needs no other flag. |

Use `-coverpkg=./...` so that a test in one package counts for a function in
another. Without it each package is measured only by its own tests.

## Output

One header line, then one line per function, method and type, sorted by id.
Two runs on the same tree and profile give identical bytes.

| Column | Content |
|--------|---------|
| id | Import path, then `.Name` or `.Type.Method`. |
| kind | `func` (functions and methods) or `type`. |
| visibility | `pub` (importable by other modules), `int` (exported but under an `internal` path) or `priv` (unexported name, or a method of an unexported type). |
| signature | Parameters and results as written in source, on one line. For a type, `implements` and the module interfaces it implements, or `-`. |
| tested | `yes` when the profile shows any block of the function ran, otherwise `no`. `-` for types. |
| callers | Number of distinct functions in the module's non-test code that name it. A call through an interface counts for the interface method, not the implementation. A call inside a package-level variable initializer is not counted, because no function owns it. `-` for types. |
| file | Path relative to the module root. |
| doc | First sentence of the doc comment, cut at 160 characters, or `-`. |
| shape | Parameter and result types with package names removed, for example `(int64,int64)(int64,error)`. `-` for types. |

`package main`, test files, constants and variables are not indexed.

`tested: yes` means a test entered the function. It does not mean a test
checked the result, so read the test before you reuse a function that handles
money or other sensitive data.

The tool runs `go list -export`, so it needs the module to build, and it
should run with the same Go toolchain the module is built with.

## Develop

    make test
    make vet

The fixture module under `testdata/fixture` and the profile
`testdata/fixture.cover` are inputs to the golden-output tests in
`cmd/funcindex`. Regenerate the profile with `go test -coverprofile` inside
the fixture directory if you change the fixture.

This repository holds generator code only. Never commit the output of a run
on a private module.
