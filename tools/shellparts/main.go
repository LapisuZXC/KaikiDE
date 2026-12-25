// Command shellparts writes shell/PartsCatalog.qml from the registry of parts,
// so the shell knows its panels and settings sections before kaikid answers,
// and without it.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
)

// catalogPart is what the shell needs of a part. Which parts are on is not in
// the file: kaikid says it.
type catalogPart struct {
	ID       feature.ID        `json:"id"`
	Panels   []feature.Panel   `json:"panels"`
	Sections []feature.Section `json:"sections"`
}

func main() {
	out := flag.String("out", "shell/PartsCatalog.qml", "file to write")
	flag.Parse()
	raw, err := catalog()
	if err == nil {
		err = os.WriteFile(*out, raw, 0o644) //nolint:gosec // G306: a source file of the repository.
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "shellparts:", err)
		os.Exit(1)
	}
}

func catalog() ([]byte, error) {
	var parts []catalogPart
	for _, p := range feature.Registry() {
		parts = append(parts, catalogPart{
			ID:       p.ID,
			Panels:   append([]feature.Panel{}, p.Panels...),
			Sections: append([]feature.Section{}, p.Sections...),
		})
	}
	raw, err := json.MarshalIndent(parts, "    ", "    ")
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, `import QtQml

// Written by "make shell-parts" from internal/feature/registry.go; do not edit.
// The parts of KaikiDE with the windows and settings sections each one brings.
QtObject {
    readonly property var parts: %s
}
`, raw), nil
}
