package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

// `kaiki help` promises --help for every command. It answers on stdout, with
// success, and nothing runs.
func TestEverySubcommandAnswersHelp(t *testing.T) {
	setupAnimCLIEnv(t)
	for _, tc := range []struct{ args, want string }{
		{"theme switch", "kaiki theme [--json] switch"},
		{"theme delete", "[--yes]"},
		{"theme import", "--force"},
		{"theme fonts set", "--mono"},
		{"theme fonts import", "fonts import <font-file>"},
		{"theme ui set", "--radius"},
		{"anim set", "[--dry-run]"},
		{"anim set", "print the resulting settings"},
		{"anim build-hyprimate", "parallel build jobs"},
		{"overlay clock", "--position"},
		{"overlay toggle", "toggle clock"},
		{"deploy apply", "--with-autostart"},
		{"deploy rollback", "undo every deploy"},
		{"deploy status", "deploy [--json] status"},
		{"pack export", "--name"},
		{"pack apply", "write files another installed pack owns"},
		{"pack remove", "remove without asking"},
		{"pack enable", "do not ask"},
		{"pack list", "pack [--json] list"},
		{"assets list", "assets [--json] list"},
		{"assets import", "minimum width"},
		{"diag logs", "logs <hypr"},
		{"diag reload", "reload [hypr"},
		{"diag shot window", "shot"},
		{"diag asset-check", "minimum image width"},
		{"calendar add", "add"},
		{"pomodoro preset", "preset"},
		{"waybar theme", "waybar"},
		{"lang next", "next"},
		{"caffeine on", "caffeine"},
		{"osd volume", "volume"},
		{"desktop set", "set"},
		{"notify settings", "settings"},
		{"sound play", "play"},
		{"login enable", "enable"},
		{"wine setup", "setup"},
		{"plugin set", "set"},
		{"feature list", "list"},
		{"config explain", "explain"},
		{"ui settings", "settings"},
		{"menu clip", "clip"},
	} {
		for _, flag := range []string{"--help", "-h"} {
			args := append(strings.Fields(tc.args), flag)
			var stdout, stderr bytes.Buffer
			code := app.RunCLI(context.Background(), args, &stdout, &stderr)
			if code != 0 || stderr.Len() != 0 || !strings.HasPrefix(stdout.String(), "Usage") || !strings.Contains(stdout.String(), tc.want) {
				t.Errorf("kaiki %v = %d, stdout %q, stderr %q; want help with %q", args, code, stdout.String(), stderr.String(), tc.want)
			}
		}
	}
}

func TestHelpOfAnUnknownSubcommandIsAnError(t *testing.T) {
	setupAnimCLIEnv(t)
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"theme", "swich", "--help"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "swich") {
		t.Errorf("exit %d, stderr %q; want 2 and the wrong name", code, stderr.String())
	}
}

// Behind "--" and as a value, --help is text.
func TestHelpBehindADoubleDashIsText(t *testing.T) {
	setupAnimCLIEnv(t)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "switch", "--", "--help"}, &stdout, &stderr); code == 0 {
		t.Errorf("exit 0 with stdout %q", stdout.String())
	}
}

// A theme delete cannot always be undone, so it asks like the other commands
// that remove something.
func TestThemeDeleteAsks(t *testing.T) {
	tmp := setupAnimCLIEnv(t)
	file := filepath.Join(tmp, "config", "kaiki", "themes", "mine.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"label":"Mine","colors":{"bg0":"#11131a","accent1":"#5ce1e6"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	there := func() bool { _, err := os.Stat(file); return err == nil }
	run := func(answer string, terminal bool, args ...string) (int, string) {
		var stdout, stderr bytes.Buffer
		in := app.Input{Reader: strings.NewReader(answer), Terminal: terminal}
		code := app.RunCLIWithInput(context.Background(), append([]string{"theme", "delete", "mine"}, args...), in, &stdout, &stderr)
		return code, stderr.String()
	}

	if code, msg := run("y\n", false); code != 2 || !strings.Contains(msg, "--yes") || !there() {
		t.Errorf("without a terminal: code %d, %q, theme there: %t", code, msg, there())
	}
	if code, msg := run("n\n", true); code != 1 || !strings.Contains(msg, "backup=") || !strings.Contains(msg, "[y/N]") || !there() {
		t.Errorf("answered no: code %d, %q, theme there: %t", code, msg, there())
	}
	if code, msg := run("\n", true, "--no-backup"); code != 1 || !strings.Contains(msg, "cannot be undone") || !there() {
		t.Errorf("no backup: code %d, %q, theme there: %t", code, msg, there())
	}
	if code, msg := run("y\n", true); code != 0 || there() {
		t.Errorf("answered yes: code %d, %q, theme there: %t", code, msg, there())
	}
}
