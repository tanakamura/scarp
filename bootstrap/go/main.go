// scarpc: a thin launcher; the CLI, I/O and publication are in compiler.go.
package main

import "os"

func main() {
	os.Exit(mainEntry(os.Args[1:]))
}
