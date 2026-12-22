// Package syshealth finds the system problems the notification hub's System
// tab lists: failed systemd units (system and user) and .pacnew files left
// by an update. It runs no pacman hook; kaikid looks again on its own.
package syshealth

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Scopes of a systemd unit.
const (
	ScopeSystem = "system"
	ScopeUser   = "user"
)

// Unit is a failed systemd unit.
type Unit struct {
	Name        string `json:"name"`
	Scope       string `json:"scope"`
	Description string `json:"description"`
}

// Pacnew is a configuration file pacman left beside the one in use.
type Pacnew struct {
	Path string    `json:"path"`
	Time time.Time `json:"time"`
}

// Report is everything the System tab shows.
type Report struct {
	Failed []Unit   `json:"failed"`
	Pacnew []Pacnew `json:"pacnew"`
}

// Runner runs a command and returns its standard output.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

type listedUnit struct {
	Unit        string `json:"unit"`
	Description string `json:"description"`
}

// FailedUnits lists failed units of the system and the user manager. A scope
// that cannot be asked is reported in the error and left out of answered;
// the other is still listed.
func FailedUnits(ctx context.Context, run Runner) (units []Unit, answered []string, err error) {
	var errs []error
	for _, scope := range []string{ScopeSystem, ScopeUser} {
		args := []string{"list-units", "--failed", "--output=json", "--no-pager", "--plain"}
		if scope == ScopeUser {
			args = append([]string{"--user"}, args...)
		}
		out, err := run(ctx, "systemctl", args...)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s units: %w", scope, err))
			continue
		}
		var listed []listedUnit
		if err := json.Unmarshal(out, &listed); err != nil {
			errs = append(errs, fmt.Errorf("%s units: %w", scope, err))
			continue
		}
		for _, l := range listed {
			units = append(units, Unit{Name: l.Unit, Scope: scope, Description: l.Description})
		}
		answered = append(answered, scope)
	}
	return units, answered, errors.Join(errs...)
}

// FindPacnew walks root (normally /etc) for *.pacnew files, newest first.
// Directories it may not read are skipped: they are root's business.
func FindPacnew(root string) []Pacnew {
	var found []Pacnew
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".pacnew") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		found = append(found, Pacnew{Path: path, Time: info.ModTime()})
		return nil
	})
	slices.SortFunc(found, func(a, b Pacnew) int {
		return cmp.Or(b.Time.Compare(a.Time), cmp.Compare(a.Path, b.Path))
	})
	return found
}

// Has reports whether the unit is in the report.
func (r Report) Has(u Unit) bool {
	return slices.ContainsFunc(r.Failed, func(x Unit) bool { return x.Name == u.Name && x.Scope == u.Scope })
}

// HasPacnew reports whether the file is in the report.
func (r Report) HasPacnew(path string) bool {
	return slices.ContainsFunc(r.Pacnew, func(x Pacnew) bool { return x.Path == path })
}

// NewProblems lists what is in after but was not in before: what kaikid
// tells the user about with a notification.
func NewProblems(before, after Report) ([]Unit, []Pacnew) {
	var units []Unit
	for _, u := range after.Failed {
		if !before.Has(u) {
			units = append(units, u)
		}
	}
	var pacnew []Pacnew
	for _, p := range after.Pacnew {
		if !before.HasPacnew(p.Path) {
			pacnew = append(pacnew, p)
		}
	}
	return units, pacnew
}
