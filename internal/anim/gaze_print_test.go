package anim_test

import (
	"os"
	"regexp"
	"testing"
)

// The eyes of the launcher are gaze's own eyes, standing still: the two
// shaders share no file, so this keeps their ink, paper and chance the same.
func TestLauncherEyeHasTheInkAndPaperOfGaze(t *testing.T) {
	t.Parallel()

	read := func(path string) string {
		raw, err := os.ReadFile(path) //nolint:gosec // G304: files of this repository.
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	kit, eye := read("gaze/kit.glsl"), read("../../shell/shaders/eye.frag")
	for _, name := range []string{"const vec3 INK", "const vec3 PAPER", "float h21"} {
		line := regexp.MustCompile(name + `( =|\().*`)
		if want, got := line.FindString(kit), line.FindString(eye); want == "" || got != want {
			t.Errorf("%s: gaze has %q, the launcher %q", name, want, got)
		}
	}
}
