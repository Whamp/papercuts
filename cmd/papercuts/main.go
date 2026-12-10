// Command papercuts records workflow friction that agents meet while they do other work.
package main

import (
	"os"

	"github.com/Whamp/papercuts/internal/buildinfo"
	"github.com/Whamp/papercuts/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}, cli.OSSystem(), buildinfo.Current()))
}
