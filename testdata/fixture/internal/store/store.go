// Package store is importable only inside the fixture module.
package store

import (
	"errors"
	"strings"

	"example.com/fixture/internal/config"
)

type record struct{ id string }

// Save stores id and returns an error when it is empty.
func Save(id string) error {
	if normalize(id) == "" {
		return errors.New("empty id")
	}
	return nil
}

// Describe names the settings value c.
func Describe(c config.Conf) string {
	return "conf " + c.Name
}

// Plain is a tested exported function with no internal types.
func Plain(s string) string {
	return strings.ToUpper(s)
}

func normalize(s string) string {
	return strings.TrimSpace(s)
}

func rowOf(r record) string {
	return r.id
}

func withConf(c config.Conf) string {
	return c.Name
}

func unusedHelper() string {
	return "x"
}

// Name returns the record id.
func (r record) Name() string {
	return rowOf(r)
}
