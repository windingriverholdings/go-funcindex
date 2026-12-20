package store

import (
	"testing"

	"example.com/fixture/internal/config"
)

func TestStore(t *testing.T) {
	if Save(" ") == nil {
		t.Fatal("save")
	}
	if Describe(config.Conf{Name: "a"}) != "conf a" {
		t.Fatal("describe")
	}
	if Plain("a") != "A" {
		t.Fatal("plain")
	}
	if (record{id: "r"}).Name() != "r" {
		t.Fatal("name")
	}
	if withConf(config.Conf{Name: "n"}) != "n" {
		t.Fatal("withConf")
	}
}
