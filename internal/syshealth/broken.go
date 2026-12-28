package syshealth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Broken is a part of KaikiDE that a system update broke, as
// scripts/repair.sh lists it.
type Broken struct {
	Name    string `json:"name"`
	Problem string `json:"problem"`
	// Plan is what a repair does, or what the user has to do when Manual.
	Plan   string `json:"plan"`
	Manual bool   `json:"manual"`
}

// repairable names the parts kaikid asks about. The script also knows the
// services, but kaikid is one of them and the other is among the failed units.
func repairable() []string { return []string{"quickshell", "hyprimate"} }

var errUnexpectedLine = errors.New("repair check: unexpected line")

// FindBroken asks the repair script what is broken. kaiki is the binary the
// script is to use.
func FindBroken(ctx context.Context, run Runner, script, kaiki string) ([]Broken, error) {
	out, err := run(ctx, "env", append([]string{"KAIKI_BIN=" + kaiki, script, "--list"}, repairable()...)...)
	if err != nil {
		return nil, fmt.Errorf("repair check: %w", err)
	}
	found := []Broken{}
	for line := range strings.Lines(string(out)) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != 4 || !slices.Contains(repairable(), f[0]) {
			return nil, fmt.Errorf("%w: %q", errUnexpectedLine, line)
		}
		found = append(found, Broken{Name: f[0], Manual: f[1] != "repair", Problem: f[2], Plan: f[3]})
	}
	return found, nil
}

// Repairable names what the script can repair without the user's help.
func (r Report) Repairable() []string {
	var names []string
	for _, b := range r.Broken {
		if !b.Manual {
			names = append(names, b.Name)
		}
	}
	return names
}

// NewlyBroken lists what is broken in after and was not in before.
func NewlyBroken(before, after Report) []Broken {
	var out []Broken
	for _, b := range after.Broken {
		if !slices.Contains(before.Broken, b) {
			out = append(out, b)
		}
	}
	return out
}
