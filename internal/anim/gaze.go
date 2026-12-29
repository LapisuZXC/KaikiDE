package anim

import (
	"bytes"
	"embed"
	"fmt"
	"os"
	"path/filepath"
)

// gazeFiles are the effect packages: manifests, shaders and compiled guests. The C sources of
// the guests stay in gaze/src and are not needed at run time.
//
//go:embed gaze/*.json gaze/*.glsl gaze/*.vert gaze/*.frag gaze/*.wasm
var gazeFiles embed.FS

// Milliseconds at normal speed, as long as the prototype the look was approved in. Move and
// resize end by themselves when the window rests; hyprimate only needs a value above zero there.
const (
	gazeOpenMS   = 1000
	gazeCloseMS  = 800
	gazeMotionMS = 900
)

// withGaze installs the packages when the gaze style is about to use them. A failure is reported,
// not returned: the style then renders as swarm, and animations are no reason to fail a theme switch.
func (s *Service) withGaze(cfg Config, res Resolution) Resolution {
	if cfg.WindowStyle != StyleGaze || res.EffectiveEngine != EngineHyprimate {
		return res
	}
	dir, err := s.installGaze()
	if err != nil {
		res.GazeError = err.Error()
		return res
	}
	res.GazeDir = dir
	return res
}

// installGaze puts the effect packages where hyprimate can read them and returns that directory.
// Only files that differ are written, so a reload does not recompile shaders that did not change.
func (s *Service) installGaze() (string, error) {
	if s.deps.DataDir == "" {
		return "", fmt.Errorf("%w: data directory is not configured", ErrInvalidConfig)
	}
	dir := filepath.Join(s.deps.DataDir, "effects", "gaze")
	entries, err := gazeFiles.ReadDir("gaze")
	if err != nil {
		return "", fmt.Errorf("read gaze effects: %w", err)
	}
	for _, entry := range entries {
		want, err := gazeFiles.ReadFile("gaze/" + entry.Name())
		if err != nil {
			return "", fmt.Errorf("read gaze effects: %w", err)
		}
		path := filepath.Join(dir, entry.Name())
		if got, err := os.ReadFile(filepath.Clean(path)); err == nil && bytes.Equal(got, want) {
			continue
		}
		if err := writeFileAtomic(path, want, 0o600); err != nil {
			return "", fmt.Errorf("install gaze effects: %w", err)
		}
	}
	return dir, nil
}

// gazeEffects is the part of the window table that names the four packages, or nothing without them.
func gazeEffects(dir string, mult float64) string {
	if dir == "" {
		return ""
	}
	line := func(event string, ms float64) string {
		return fmt.Sprintf("\t\t\t\t\t%s = { effect = %q, effect_duration = %.0f },\n", event, filepath.Join(dir, event+".json"), ms)
	}
	return line("open", gazeOpenMS*mult) + line("close", gazeCloseMS*mult) + line("move", gazeMotionMS) + line("resize", gazeMotionMS)
}
