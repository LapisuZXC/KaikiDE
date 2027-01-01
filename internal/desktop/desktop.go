// Package desktop owns the settings of the desktop that belong to no theme:
// the idle timeouts (lock, screens off, suspend) and the on-screen display of
// the volume and brightness keys, the style of the shell, and the launcher. They live in ~/.config/kaiki/desktop.json;
// hypridle.conf is rendered from the idle half.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
)

// Sentinel errors.
var (
	// ErrInvalidValue reports a value outside its range or an unknown field name.
	ErrInvalidValue = errors.New("invalid desktop setting")
	// ErrInvalidFile reports a desktop.json that does not parse or holds a value out of range.
	ErrInvalidFile = errors.New("invalid desktop settings file")
	// ErrUserManaged reports an idle change while a file of the user's decides the timeouts.
	ErrUserManaged = errors.New("idle timeouts are managed by your own file")
)

// The ranges. An idle time may also be 0, which means never.
const (
	idleMin      = 30
	idleMax      = 86400
	stepMin      = 1
	stepMax      = 50
	timeoutMSMin = 300
	timeoutMSMax = 10000
)

// The styles of the shell: Kaiki, with its kanji marks, talismans and shrine
// (the default), and Plain, without them.
const (
	StyleKaiki = "kaiki"
	StylePlain = "plain"
)

// The launchers: rofi (the default), and Eyes, the shell's own.
const (
	LauncherRofi = "rofi"
	LauncherEyes = "eyes"
)

const (
	styleField    = "style"
	launcherField = "launcher"
	showField     = "osd.show"
)

// Styles lists the styles, the default first.
func Styles() []string { return []string{StyleKaiki, StylePlain} }

// Launchers lists the launchers, the default first.
func Launchers() []string { return []string{LauncherRofi, LauncherEyes} }

// Idle holds the idle times in seconds; 0 means never.
type Idle struct {
	Lock    int `json:"lock"`
	DPMS    int `json:"dpms"`
	Suspend int `json:"suspend"`
}

// OSD holds the size of one press of a volume or brightness key, in percent,
// how long the on-screen display stays, in milliseconds, and whether a press
// shows it at all.
type OSD struct {
	Show           bool `json:"show"`
	VolumeStep     int  `json:"volume_step"`
	BrightnessStep int  `json:"brightness_step"`
	TimeoutMS      int  `json:"timeout_ms"`
}

// Settings are the values in effect.
type Settings struct {
	// Style is the look every surface of the shell follows.
	Style string `json:"style"`
	// Launcher is the one `kaiki ui launcher` opens.
	Launcher string `json:"launcher"`
	Idle     Idle   `json:"idle"`
	OSD      OSD    `json:"osd"`
}

// Defaults are the values KaikiDE ships.
func Defaults() Settings {
	idle := hypridle.DefaultTimeouts()
	return Settings{
		Style:    StyleKaiki,
		Launcher: LauncherRofi,
		Idle:     Idle{Lock: idle.Lock, DPMS: idle.DPMS, Suspend: idle.Suspend},
		OSD:      OSD{Show: true, VolumeStep: 5, BrightnessStep: 10, TimeoutMS: 1500},
	}
}

// IdlePatch is the idle half of a Patch.
type IdlePatch struct {
	Lock    *int `json:"lock,omitempty"`
	DPMS    *int `json:"dpms,omitempty"`
	Suspend *int `json:"suspend,omitempty"`
}

// OSDPatch is the OSD half of a Patch.
type OSDPatch struct {
	Show           *bool `json:"show,omitempty"`
	VolumeStep     *int  `json:"volume_step,omitempty"`
	BrightnessStep *int  `json:"brightness_step,omitempty"`
	TimeoutMS      *int  `json:"timeout_ms,omitempty"`
}

// Patch names the settings to change; a field left out keeps its value. It
// is also the shape of desktop.json, which holds only what differs from the
// defaults.
type Patch struct {
	Style    *string   `json:"style,omitempty"`
	Launcher *string   `json:"launcher,omitempty"`
	Idle     IdlePatch `json:"idle,omitzero"`
	OSD      OSDPatch  `json:"osd,omitzero"`
}

// field ties a setting's name to where it lives in a Patch and in Settings.
type field struct {
	name     string
	idle     bool
	min, max int
	patch    func(*Patch) **int
	value    func(*Settings) *int
}

func fields() []field {
	return []field{
		{"idle.lock", true, idleMin, idleMax, func(p *Patch) **int { return &p.Idle.Lock }, func(s *Settings) *int { return &s.Idle.Lock }},
		{"idle.dpms", true, idleMin, idleMax, func(p *Patch) **int { return &p.Idle.DPMS }, func(s *Settings) *int { return &s.Idle.DPMS }},
		{"idle.suspend", true, idleMin, idleMax, func(p *Patch) **int { return &p.Idle.Suspend }, func(s *Settings) *int { return &s.Idle.Suspend }},
		{"osd.volume_step", false, stepMin, stepMax, func(p *Patch) **int { return &p.OSD.VolumeStep }, func(s *Settings) *int { return &s.OSD.VolumeStep }},
		{"osd.brightness_step", false, stepMin, stepMax, func(p *Patch) **int { return &p.OSD.BrightnessStep }, func(s *Settings) *int { return &s.OSD.BrightnessStep }},
		{"osd.timeout_ms", false, timeoutMSMin, timeoutMSMax, func(p *Patch) **int { return &p.OSD.TimeoutMS }, func(s *Settings) *int { return &s.OSD.TimeoutMS }},
	}
}

// Fields lists the names of the settings, as `reset` takes them.
func Fields() []string {
	names := []string{styleField, launcherField}
	for _, f := range fields() {
		names = append(names, f.name)
	}
	return append(names, showField)
}

func oneOf(field string, v *string, allowed []string) error {
	if v == nil || slices.Contains(allowed, *v) {
		return nil
	}
	return fmt.Errorf("%w: %s %q (one of %s)", ErrInvalidValue, field, *v, strings.Join(allowed, ", "))
}

// validate checks every value a patch names against its range.
func (p Patch) validate() error {
	if err := errors.Join(oneOf(styleField, p.Style, Styles()), oneOf(launcherField, p.Launcher, Launchers())); err != nil {
		return err
	}
	for _, f := range fields() {
		v := *f.patch(&p)
		if v == nil || (f.idle && *v == 0) {
			continue
		}
		if *v < f.min || *v > f.max {
			never := ""
			if f.idle {
				never = ", or 0 for never"
			}
			return fmt.Errorf("%w: %s %d out of range [%d,%d]%s", ErrInvalidValue, f.name, *v, f.min, f.max, never)
		}
	}
	return nil
}

// over returns base with the patch's values on top.
func (p Patch) over(base Settings) Settings {
	if p.Style != nil {
		base.Style = *p.Style
	}
	if p.Launcher != nil {
		base.Launcher = *p.Launcher
	}
	for _, f := range fields() {
		if v := *f.patch(&p); v != nil {
			*f.value(&base) = *v
		}
	}
	if p.OSD.Show != nil {
		base.OSD.Show = *p.OSD.Show
	}
	return base
}

// names lists the settings the patch holds, in the order of Fields.
func (p Patch) names() []string {
	out := []string{}
	if p.Style != nil {
		out = append(out, styleField)
	}
	if p.Launcher != nil {
		out = append(out, launcherField)
	}
	for _, f := range fields() {
		if *f.patch(&p) != nil {
			out = append(out, f.name)
		}
	}
	if p.OSD.Show != nil {
		out = append(out, showField)
	}
	return out
}

// touchesIdle reports whether a patch or a reset names an idle time.
func touchesIdle(p Patch, reset []string) bool {
	if p.Idle != (IdlePatch{}) {
		return true
	}
	return slices.ContainsFunc(reset, func(name string) bool { return strings.HasPrefix(name, "idle.") })
}

// merge puts patch over cur, drops the reset fields, and drops every value
// that is the default: the file holds only what the user changed, so a
// default that changes in a later release still reaches them. The style is
// kept even when it is the default: without one the notification layout
// decides, so Kaiki picked by hand is not the same as no pick.
func merge(cur, patch Patch, reset []string) Patch {
	if patch.Style != nil {
		cur.Style = patch.Style
	}
	if slices.Contains(reset, styleField) {
		cur.Style = nil
	}
	def := Defaults()
	for _, f := range fields() {
		dst := f.patch(&cur)
		if v := *f.patch(&patch); v != nil {
			*dst = v
		}
		if slices.Contains(reset, f.name) || (*dst != nil && **dst == *f.value(&def)) {
			*dst = nil
		}
	}
	cur.OSD.Show = mergeOne(cur.OSD.Show, patch.OSD.Show, slices.Contains(reset, showField), def.OSD.Show)
	cur.Launcher = mergeOne(cur.Launcher, patch.Launcher, slices.Contains(reset, launcherField), def.Launcher)
	return cur
}

// mergeOne is merge for a setting that is no number.
func mergeOne[T comparable](cur, patch *T, reset bool, def T) *T {
	if patch != nil {
		cur = patch
	}
	if reset || (cur != nil && *cur == def) {
		return nil
	}
	return cur
}

func samePatch(a, b Patch) bool {
	return a.over(Defaults()) == b.over(Defaults()) && slices.Equal(a.names(), b.names())
}

// CommandRunner runs an external program; tests replace it.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)
}

// Deps configures a Service.
type Deps struct {
	// ConfigDir is $XDG_CONFIG_HOME.
	ConfigDir string
	// Runner restarts hypridle after an idle change; nil never restarts.
	Runner CommandRunner
	// Live says a graphical session is running, so there is a hypridle to restart.
	Live bool
	// DerivedStyle gives the style in force while desktop.json names none, and
	// the file it follows from: before there was a style, the layout of the
	// notifications decided the look. "" is the default style; nil derives none.
	DerivedStyle func() (style, file string)
}

// Service reads and writes desktop.json. It keeps no copy of the file: a hand
// edit is read on the next call.
type Service struct {
	deps Deps
}

// New returns a Service over deps.
func New(deps Deps) *Service { return &Service{deps: deps} }

func (s *Service) file() string {
	return filepath.Join(s.deps.ConfigDir, "kaiki", "desktop.json")
}

func (s *Service) hypridleFile() string {
	return filepath.Join(s.deps.ConfigDir, "hypr", "hypridle.conf")
}

func (i Idle) timeouts() hypridle.Timeouts {
	return hypridle.Timeouts{Lock: i.Lock, DPMS: i.DPMS, Suspend: i.Suspend}
}
