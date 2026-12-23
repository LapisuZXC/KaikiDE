// Command soundgen renders KaikiDE's bundled sound theme. `make sounds`
// runs it; the files it writes are committed, so building or installing
// KaikiDE needs no audio tooling.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/LapisuZXC/KaikiDE/tools/soundgen/shrine"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("soundgen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "configs/sounds", "directory that receives the theme directory")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: soundgen [-out <dir>]")
		return 2
	}
	dir, total, err := shrine.Write(*out)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "soundgen: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%s: %d bytes\n", dir, total)
	return 0
}
