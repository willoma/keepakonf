// Command keepakonf applies a user-declared expected configuration to
// a personal Linux system and detects drift.
package main

import "os"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
