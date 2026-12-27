package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
)

const shellDir = "../../shell"

func TestTheShellCarriesTheRegistryAsItIs(t *testing.T) {
	want, err := catalog()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(shellDir, "PartsCatalog.qml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("shell/PartsCatalog.qml differs from internal/feature/registry.go; run make shell-parts")
	}
}

// The hub finds a section by the sectionId of its file, so the registry and
// the file have to agree on it.
func TestEverySlotOfTheRegistryHasItsFile(t *testing.T) {
	idRe := regexp.MustCompile(`(?m)^\s*sectionId:\s*"([a-z]+)"`)
	listed := map[string]bool{}
	for _, p := range feature.Registry() {
		for _, panel := range p.Panels {
			if _, err := os.Stat(filepath.Join(shellDir, panel.Source)); err != nil {
				t.Errorf("panel %s: %v", panel.Name, err)
			}
		}
		for _, section := range p.Sections {
			listed[section.Source] = true
			if section.Title == "" {
				t.Errorf("section %s has no title for the hub's column", section.ID)
			}
			raw, err := os.ReadFile(filepath.Join(shellDir, section.Source))
			if err != nil {
				t.Errorf("section %s: %v", section.ID, err)
				continue
			}
			if id := idRe.FindSubmatch(raw); id == nil || string(id[1]) != section.ID {
				t.Errorf("%s names its section %q, the registry %q", section.Source, id, section.ID)
			}
		}
	}
	tabs, err := filepath.Glob(filepath.Join(shellDir, "*Tab.qml"))
	if err != nil || len(tabs) == 0 {
		t.Fatalf("no section files found: %v", err)
	}
	for _, f := range tabs {
		if !listed[filepath.Base(f)] {
			t.Errorf("%s is a section the registry does not list", filepath.Base(f))
		}
	}
}
