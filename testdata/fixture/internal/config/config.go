// Package config holds a type that must not leak into promoted signatures.
package config

// Conf is a module-internal settings value.
type Conf struct{ Name string }
