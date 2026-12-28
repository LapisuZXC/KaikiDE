// Package syshealth finds the system problems the notification hub's System
// tab lists: failed systemd units (system and user), .pacnew files left by an
// update, and parts of KaikiDE an update broke. It runs no pacman hook; kaikid looks again on its own.
package syshealth

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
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
	Broken []Broken `json:"broken"`
	// Repairing is set while the repair script runs.
	Repairing bool `json:"repairing"`
	// Unanswered lists the scopes systemd could not be asked about, so the tab
	// says so instead of "all quiet".
	Unanswered []string `json:"unanswered"`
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

// Merge builds the next report from a look: units from the scopes that
// answered, the previous ones of a scope that did not (a hiccup must not make
// them new again), and pacnew, or the previous list when nil. What is broken
// is carried over.
func Merge(prev Report, failed []Unit, answered []string, pacnew []Pacnew) Report {
	next := Report{Failed: append([]Unit{}, failed...), Pacnew: pacnew, Broken: append([]Broken{}, prev.Broken...), Unanswered: []string{}}
	for _, u := range prev.Failed {
		if !slices.Contains(answered, u.Scope) {
			next.Failed = append(next.Failed, u)
		}
	}
	for _, scope := range []string{ScopeSystem, ScopeUser} {
		if !slices.Contains(answered, scope) {
			next.Unanswered = append(next.Unanswered, scope)
		}
	}
	if next.Pacnew == nil {
		next.Pacnew = append([]Pacnew{}, prev.Pacnew...)
	}
	return next
}

// StillThere drops the files that are gone: merged and removed by hand.
func StillThere(list []Pacnew) []Pacnew {
	out := make([]Pacnew, 0, len(list))
	for _, p := range list {
		if _, err := os.Lstat(p.Path); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// unitCooldown is how long a unit stays quiet after it was announced: a timer
// that fails on every run must not fill the history.
const unitCooldown = time.Hour

// Announcer decides which failed units deserve a notification.
type Announcer struct {
	seen map[string]bool      // scopes that answered at least once
	told map[string]time.Time // scope/name → when it was announced
}

// NewAnnouncer starts with no scope seen: each scope's first answer is
// only listed, as problems there before kaikid started.
func NewAnnouncer() *Announcer {
	return &Announcer{seen: map[string]bool{}, told: map[string]time.Time{}}
}

// Units returns the failed units to announce now.
func (a *Announcer) Units(failed []Unit, answered []string, now time.Time) []Unit {
	var out []Unit
	for _, u := range failed {
		key := u.Scope + "/" + u.Name
		if !a.seen[u.Scope] || !slices.Contains(answered, u.Scope) {
			a.told[key] = now
			continue
		}
		if last, ok := a.told[key]; ok && now.Sub(last) < unitCooldown {
			continue
		}
		a.told[key] = now
		out = append(out, u)
	}
	for _, scope := range answered {
		a.seen[scope] = true
	}
	return out
}
