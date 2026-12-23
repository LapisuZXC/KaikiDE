package targets_test

import (
	"errors"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/targets"
)

func TestParse(t *testing.T) {
	t.Parallel()
	file, err := targets.Parse([]byte(`{"builtin":{"obsidian":true},"targets":[{"name":"x","output":"~/x","reload_cmd":["a","b"]}]}`))
	if err != nil || !file.Builtin["obsidian"] || len(file.Targets) != 1 || file.Targets[0].Output != "~/x" || len(file.Targets[0].ReloadCmd) != 2 {
		t.Errorf("Parse = (%+v, %v)", file, err)
	}
	if _, err := targets.Parse([]byte(`{"targets":[`)); !errors.Is(err, targets.ErrInvalid) {
		t.Errorf("Parse of broken JSON: err = %v, want ErrInvalid", err)
	}
}

func TestExpandPath(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"~/.config/x":  "/home/u/.config/x",
		"~/a/../b":     "/home/u/b",
		"~/../u/c":     "/home/u/c",
		"/srv//x":      "/srv/x",
		"relative/x":   "",
		"~other/x":     "",
		"":             "",
		"~/two\nlines": "",
	} {
		got, err := targets.ExpandPath("/home/u", raw)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("ExpandPath(%q) = (%q, %v), want %q", raw, got, err, want)
		}
	}
	if _, err := targets.ExpandPath("", "~/x"); !errors.Is(err, targets.ErrInvalid) {
		t.Errorf("ExpandPath without a home: err = %v, want ErrInvalid", err)
	}
}
