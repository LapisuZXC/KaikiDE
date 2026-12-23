// Package osd applies a brightness or volume key press and reads back the level
// the on-screen display shows. Keeping both steps here leaves the Quickshell OSD
// a pure view: it draws whatever level it is handed and never polls the system.
package osd

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Sentinel errors.
var (
	// ErrUnknown means the kind or the action is not one the OSD supports.
	ErrUnknown = errors.New("osd: unknown kind or action")
	// ErrParse means wpctl or brightnessctl printed something unexpected.
	ErrParse = errors.New("osd: cannot parse the level")
	// ErrCommand means wpctl or brightnessctl failed.
	ErrCommand = errors.New("osd: command failed")
)

// Kind is what the key controls.
type Kind string

// Action is what the key does.
type Action string

// The kinds and actions the media keys map to.
const (
	Volume     Kind   = "volume"
	Brightness Kind   = "brightness"
	Up         Action = "up"
	Down       Action = "down"
	Mute       Action = "mute"
)

const sink = "@DEFAULT_AUDIO_SINK@"

// Steps is how far one key press moves the level, in percent. A step of 0
// is the default.
type Steps struct {
	Volume     int
	Brightness int
}

// DefaultSteps match the keybinds KaikiDE shipped before the OSD, so the keys feel the same.
func DefaultSteps() Steps { return Steps{Volume: 5, Brightness: 10} }

func (s Steps) volume() string {
	return strconv.Itoa(orDefault(s.Volume, DefaultSteps().Volume)) + "%"
}

func (s Steps) brightness() string {
	return strconv.Itoa(orDefault(s.Brightness, DefaultSteps().Brightness)) + "%"
}

func orDefault(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// Level is what the OSD shows after a key press.
type Level struct {
	Kind    Kind `json:"kind"`
	Percent int  `json:"percent"`
	Muted   bool `json:"muted"`
}

// CommandRunner runs an external program; tests replace it.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)
}

// Service applies key presses through Runner, in steps of Steps.
type Service struct {
	Runner CommandRunner
	Steps  Steps
}

// Commands is CommandsWith at the default steps.
func Commands(kind Kind, action Action) (apply, read []string, err error) {
	return CommandsWith(kind, action, DefaultSteps())
}

// CommandsWith returns the argv that applies action to kind and the argv that reads
// the new level. read is nil when apply already prints the level (brightnessctl -m).
func CommandsWith(kind Kind, action Action, steps Steps) (apply, read []string, err error) {
	switch kind {
	case Volume:
		return volumeCommands(action, steps.volume())
	case Brightness:
		return brightnessCommands(action, steps.brightness())
	default:
		return nil, nil, fmt.Errorf("%w: kind %q", ErrUnknown, kind)
	}
}

func volumeCommands(action Action, volumeStep string) (apply, read []string, err error) {
	read = []string{"wpctl", "get-volume", sink}
	switch action {
	case Up:
		// Without a limit wpctl amplifies past 100% for as long as the key is
		// held. Only the way up has one: on the way down it would make a
		// volume set above 100% elsewhere jump instead of step.
		return []string{"wpctl", "set-volume", "--limit", "1.0", sink, volumeStep + "+"}, read, nil
	case Down:
		return []string{"wpctl", "set-volume", sink, volumeStep + "-"}, read, nil
	case Mute:
		return []string{"wpctl", "set-mute", sink, "toggle"}, read, nil
	default:
		return nil, nil, fmt.Errorf("%w: volume action %q", ErrUnknown, action)
	}
}

func brightnessCommands(action Action, brightnessStep string) (apply, read []string, err error) {
	switch action {
	case Up:
		return []string{"brightnessctl", "-m", "s", brightnessStep + "+"}, nil, nil
	case Down:
		return []string{"brightnessctl", "-m", "s", brightnessStep + "-"}, nil, nil
	default:
		return nil, nil, fmt.Errorf("%w: brightness action %q", ErrUnknown, action)
	}
}

// Apply performs action on kind and returns the resulting level.
func (s Service) Apply(ctx context.Context, kind Kind, action Action) (Level, error) {
	apply, read, err := CommandsWith(kind, action, s.Steps)
	if err != nil {
		return Level{}, err
	}
	out, err := s.run(ctx, apply)
	if err != nil {
		return Level{}, err
	}
	if read != nil {
		if out, err = s.run(ctx, read); err != nil {
			return Level{}, err
		}
	}
	if kind == Volume {
		return ParseVolume(out)
	}
	return ParseBrightness(out)
}

func (s Service) run(ctx context.Context, argv []string) (string, error) {
	out, errOut, err := s.Runner.Run(ctx, argv[0], argv[1:]...)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w (%s)", ErrCommand, strings.Join(argv, " "), err, strings.TrimSpace(errOut))
	}
	return out, nil
}

// ParseVolume reads `wpctl get-volume` output such as "Volume: 0.45 [MUTED]".
func ParseVolume(out string) (Level, error) {
	fields := strings.Fields(out)
	if len(fields) < 2 || fields[0] != "Volume:" {
		return Level{}, fmt.Errorf("%w: wpctl printed %q", ErrParse, strings.TrimSpace(out))
	}
	v, err := strconv.ParseFloat(fields[1], 64)
	if err != nil || v < 0 {
		return Level{}, fmt.Errorf("%w: wpctl printed %q", ErrParse, strings.TrimSpace(out))
	}
	return Level{Kind: Volume, Percent: int(math.Round(v * 100)), Muted: strings.Contains(out, "[MUTED]")}, nil
}

// ParseBrightness reads `brightnessctl -m` output such as
// "amdgpu_bl1,backlight,58982,90%,65535"; with several devices the first wins.
func ParseBrightness(out string) (Level, error) {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	fields := strings.Split(line, ",")
	if len(fields) < 4 || !strings.HasSuffix(fields[3], "%") {
		return Level{}, fmt.Errorf("%w: brightnessctl printed %q", ErrParse, line)
	}
	p, err := strconv.Atoi(strings.TrimSuffix(fields[3], "%"))
	if err != nil || p < 0 {
		return Level{}, fmt.Errorf("%w: brightnessctl printed %q", ErrParse, line)
	}
	return Level{Kind: Brightness, Percent: p}, nil
}

// ShowArgs is the `qs` argv that hands level to the shell's OSD (shell/OsdOverlay.qml).
func ShowArgs(l Level) []string {
	return []string{"ipc", "-c", "kaiki", "call", "osd", "level", string(l.Kind), strconv.Itoa(l.Percent), strconv.FormatBool(l.Muted)}
}
