// Package shapes is the importable part of the fixture module.
package shapes

import "context"

// Rounder rounds a whole number.
type Rounder interface {
	Round(n int) int
}

// Half rounds down to an even number.
type Half struct{}

// Round returns n rounded down to the nearest even number.
func (Half) Round(n int) int {
	return n - n%2
}

// Add returns the sum of a and b. A second sentence is not in the index.
func Add(a, b int) int {
	return a + b
}

// Total adds every value in xs using Add.
func Total(xs []int) int {
	sum := 0
	for _, x := range xs {
		sum = Add(sum, x)
	}
	return sum
}

// Untested has no test that runs it.
func Untested() string {
	return "never run"
}

// Pairs counts the elements of xs.
func Pairs[T any](xs []T) int {
	return len(xs)
}

// Wait blocks until ctx is done.
func Wait(ctx context.Context, f func(string) string) (string, error) {
	<-ctx.Done()
	return f("done"), ctx.Err()
}

// Empty has no statements, yet the profile lists a block for it that ran.
func Empty() {}

type hidden struct{}

// Name returns a fixed name.
func (hidden) Name() string { return "hidden" }

// Namer names things.
type Namer interface{ Name() string }
