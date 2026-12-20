// Command tool exists so the fixture has a main package that calls the library.
package main

import (
	"fmt"

	"example.com/fixture/internal/store"
	"example.com/fixture/shapes"
)

func main() {
	fmt.Println(shapes.Add(1, 2), store.Save("a"), shapes.Total(nil))
}
