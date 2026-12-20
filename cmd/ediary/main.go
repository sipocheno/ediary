package main

import "os"

func main() {
	os.Exit(newCLIApp(os.Stdout, os.Stderr).run(os.Args[1:]))
}
