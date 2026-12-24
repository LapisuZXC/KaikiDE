package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackUpgradeCommand(t *testing.T) {
	home := isolateThemeHome(t)
	state := filepath.Join(home, ".local", "state", "kaiki", "packs", "jp")
	lua, foo := filepath.Join(home, ".config", "hypr", "user.d", "jp.lua"), filepath.Join(home, ".config", "foo")
	one := appPack(t, "jp", map[string]string{
		"wm/hypr/user.d/jp.lua": "-- one\n", "wm/hypr/user.d/old.lua": "-- one\n", "config/foo/a": "one", "wm/hypr/user.lua": "-- one\n",
		"packages/pkg_user.lst": "fd\nfoliate\n", "themes/jp-own.json": "{}",
	})
	two := appPack(t, "jp", map[string]string{"wm/hypr/user.d/jp.lua": "-- two\n", "config/foo/a": "two", "packages/pkg_user.lst": "fd\n"})
	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", one); code != 0 {
		t.Fatalf("apply: %q", stderr)
	}
	for path, body := range map[string]string{lua: "-- mine\n", filepath.Join(foo, "a"): "mine", filepath.Join(home, ".config", "hypr", "user.lua"): "-- mine\n"} {
		mustWriteAppFile(t, path, body)
	}

	// The user agrees to the plan, so the run must find it unchanged.
	code, out, plan := runPackCLI(t, "y\n", true, "apply", two)
	if code != 0 {
		t.Fatalf("upgrade: code=%d %q", code, plan)
	}
	assertContainsAll(t, "plan", plan, "removed=2", "You and the pack both changed:", "yours would stay; the pack's new version would be "+filepath.Join(state, "new"), "What stays of the earlier version:")
	assertContainsAll(t, "report", out,
		"yours stays; the pack's new version is "+filepath.Join(state, "new", "config", "hypr", "user.d", "jp.lua"),
		"--replace-edited="+lua,
		"The pack's new version: "+filepath.Join(state, "new", "config", "foo"),
		"with your versions of its files kept elsewhere: --replace-config=foo",
		filepath.Join(home, ".config", "hypr", "user.lua")+": changed",
		"packages that only the earlier version needed (kaiki uninstalls none): foliate",
	)
	if strings.Contains(out, "kaiki-backup") {
		t.Errorf("the report speaks of backups:\n%s", out)
	}
	if code, out, _ = runPackCLI(t, "", false, "apply", "--yes", two); code != 0 || strings.Contains(out, "both changed") {
		t.Errorf("applied again: code=%d\n%s", code, out)
	}
	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", "--replace-edited=~/nope", two); code != 2 || !strings.Contains(stderr, "the pack writes no such file") {
		t.Errorf("a wrong path: code=%d %q", code, stderr)
	}
	code, out, stderr := runPackCLI(t, "", false, "apply", "--yes", "--replace-edited=~/.config/hypr/user.d/jp.lua", "--replace-config=foo", two)
	if code != 0 || !strings.Contains(out, "Moved your edited "+lua+" to "+filepath.Join(state, "saved", "user.d", "jp.lua")) {
		t.Errorf("replace: code=%d %q\n%s", code, stderr, out)
	}
	for path, want := range map[string]string{lua: "-- two\n", filepath.Join(foo, "a"): "two"} {
		if got, err := os.ReadFile(filepath.Clean(path)); err != nil || string(got) != want {
			t.Errorf("%s = %q (%v), want %q", path, got, err, want)
		}
	}
}

// The advice has to work when it is typed as it is printed.
func TestRunCLIPackReplaceEditedAdviceIsQuoted(t *testing.T) {
	rel := "apps/templates/it's a, b.tmpl"
	one, two := appPack(t, "p", map[string]string{rel: "-- one\n"}), appPack(t, "p", map[string]string{rel: "-- two\n"})
	home := isolateThemeHome(t)
	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", one); code != 0 {
		t.Fatal(stderr)
	}
	lua := filepath.Join(home, ".config", "kaiki", "templates", "it's a, b.tmpl")
	mustWriteAppFile(t, lua, "-- mine\n")
	_, out, _ := runPackCLI(t, "", false, "apply", "--yes", two)
	_, advice, found := strings.Cut(out, "apply again with ")
	advice, _, _ = strings.Cut(advice, ", or =all")
	if !found {
		t.Fatalf("no advice in:\n%s", out)
	}
	arg, err := exec.CommandContext(t.Context(), "sh", "-c", "printf %s "+advice).Output() //nolint:gosec // G204: the shell reads what the user would type
	if err != nil {
		t.Fatalf("%s: %v", advice, err)
	}
	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", string(arg), two); code != 0 {
		t.Fatalf("%s: %s", advice, stderr)
	}
	if raw, err := os.ReadFile(lua); err != nil || string(raw) != "-- two\n" { //nolint:gosec // G304: a file of the test
		t.Errorf("the file = %q, %v", raw, err)
	}
}
