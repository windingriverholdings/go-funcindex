package shapes

import (
	"context"
	"testing"
)

func TestShapes(t *testing.T) {
	if (Half{}).Round(5) != 4 {
		t.Fatal("round")
	}
	if Total([]int{1, 2, 3}) != 6 {
		t.Fatal("total")
	}
	if Pairs([]string{"a"}) != 1 {
		t.Fatal("pairs")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if s, _ := Wait(ctx, func(s string) string { return s }); s != "done" {
		t.Fatal("wait")
	}
	if (hidden{}).Name() != "hidden" {
		t.Fatal("name")
	}
	Empty()
}
