package app_test

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func TestHelpListsEveryCommandOnOneLine(t *testing.T) {
	t.Parallel()

	// Every command the dispatcher accepts, in the order help should list them.
	kaikiCommands := []string{
		"theme", "anim", "ui", "launcher", "menu", "tui", "calendar", "pomodoro", "overlay",
		"waybar", "lang", "caffeine", "osd", "desktop", "notify", "sound", "assets", "deploy", "login", "wine", "pack", "plugin", "feature", "config", "diag", "version", "help",
	}
	var out, errOut bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"help"}, &out, &errOut); code != 0 {
		t.Fatalf("help exit = %d, stderr %q", code, errOut.String())
	}
	help := out.String()
	var listed []string
	for _, line := range strings.Split(help, "\n") {
		// A command row: two-space indent, the name, then a summary sentence.
		if m := regexp.MustCompile(`^  ([a-z]+)\s{2,}(\S.*)$`).FindStringSubmatch(line); m != nil {
			listed = append(listed, m[1])
		}
	}
	if strings.Join(listed, ",") != strings.Join(kaikiCommands, ",") {
		t.Errorf("help rows = %v, want %v\n%s", listed, kaikiCommands, help)
	}
	if !strings.Contains(help, "kaiki <command> --help") {
		t.Errorf("help does not point to per-command help:\n%s", help)
	}
}

func TestUnknownCommandPointsToHelp(t *testing.T) {
	t.Parallel()

	var out, errOut bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"themes"}, &out, &errOut); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "kaiki help") {
		t.Errorf("stderr = %q, want a pointer to kaiki help", errOut.String())
	}
}
