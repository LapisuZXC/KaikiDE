//go:build !windows

// Command winprobe tests fullscreen windows under Wine. Built for Windows it is
// the program under test; built for Linux it checks a screenshot of that program.
//
//	GOOS=windows GOARCH=386 go build -o winprobe-386.exe ./tools/winprobe
//	go run ./tools/winprobe screenshot.png
package main

import (
	"errors"
	"fmt"
	"image/png"
	"os"

	"github.com/LapisuZXC/KaikiDE/tools/winprobe/pattern"
)

var errArtifacts = errors.New("not edge to edge")

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: winprobe <screenshot.png>")
		os.Exit(2)
	}
	if err := check(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "winprobe:", err)
		os.Exit(1)
	}
}

func check(path string) error {
	f, err := os.Open(path) //nolint:gosec // The path is the tool's argument.
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	problems := pattern.Check(img)
	for _, p := range problems {
		fmt.Println(p)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s: %w", path, errArtifacts)
	}
	fmt.Printf("%s: %dx%d, edge to edge\n", path, img.Bounds().Dx(), img.Bounds().Dy())
	return nil
}
