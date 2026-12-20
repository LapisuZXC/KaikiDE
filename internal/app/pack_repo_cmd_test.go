package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// addonPackRepo makes a git repository laid out like an add-on pack (a
// Neovim config, a Japanese input pack): the kaiki pack format at its root.
func addonPackRepo(t *testing.T) string {
	t.Helper()
	// makepkg's check() runs the tests in a clean chroot without git.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := filepath.Join(t.TempDir(), "kaiki-nvim.git")
	mustWriteAppFile(t, filepath.Join(repo, "pack.json"), `{
  "version": 1,
  "name": "kaiki-nvim",
  "description": "Neovim config for KaikiDE",
  "pack_version": "0.1.0",
  "homepage": "https://example.com/kaiki-nvim"
}`)
	mustWriteAppFile(t, filepath.Join(repo, "packages", "pkg_user.lst"), "neovim\nripgrep # search\n")
	mustWriteAppFile(t, filepath.Join(repo, "wm", "hypr", "user.lua"), "-- pack binds\n")
	mustWriteAppFile(t, filepath.Join(repo, "README.md"), "pack\n")
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "init"},
	} {
		//nolint:gosec // G204: fixed git binary and test-owned arguments.
		cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return "file://" + repo
}

func runPackCLI(t *testing.T, input string, terminal bool, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	in := app.Input{Reader: strings.NewReader(input), Terminal: terminal}
	code := app.RunCLIWithInput(context.Background(), append([]string{"pack"}, args...), in, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// The dry-run plan of a pack from a git URL names the pack, the URL and the
// packages the user installs themselves, and changes nothing.
func TestRunCLIPackApplyGitURLDryRun(t *testing.T) {
	url := addonPackRepo(t)
	home := isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "apply", "--dry-run", url)
	if code != 0 {
		t.Fatalf("dry-run: code=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{
		"Dry-run pack " + url,
		"kaiki-nvim 0.1.0: Neovim config for KaikiDE",
		"https://example.com/kaiki-nvim",
		"hypr-user",
		"neovim ripgrep",
		"sudo pacman -S --needed neovim ripgrep",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("plan lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "hypr", "user.lua")); !os.IsNotExist(err) {
		t.Errorf("dry-run wrote user.lua (err=%v)", err)
	}
}

// A pack from the network writes Lua that Hyprland runs, so it is applied
// only after the user agrees, exactly like kaiki deploy apply.
func TestRunCLIPackApplyGitURLNeedsConsent(t *testing.T) {
	url := addonPackRepo(t)
	home := isolateThemeHome(t)
	userLua := filepath.Join(home, ".config", "hypr", "user.lua")

	if code, _, stderr := runPackCLI(t, "", false, "apply", url); code != 2 || !strings.Contains(stderr, "--yes") {
		t.Errorf("non-interactive apply = (%d, %q), want exit 2 with a --yes hint", code, stderr)
	}
	code, _, stderr := runPackCLI(t, "n\n", true, "apply", url)
	if code != 1 || !strings.Contains(stderr, "Apply this pack?") || !strings.Contains(stderr, "hypr-user") {
		t.Errorf("declined apply = (%d, %q), want exit 1 after the plan and the question", code, stderr)
	}
	if _, err := os.Stat(userLua); !os.IsNotExist(err) {
		t.Fatalf("refused apply wrote user.lua (err=%v)", err)
	}

	code, out, stderr := runPackCLI(t, "y\n", true, "--json", "apply", url)
	if code != 0 {
		t.Fatalf("confirmed apply: code=%d stderr=%q", code, stderr)
	}
	var rep deploy.PackReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode report: %v\n%s", err, out)
	}
	if rep.PackPath != url || rep.SnapshotID == "" || !slices.Equal(rep.Packages, []string{"neovim", "ripgrep"}) {
		t.Errorf("report = %+v", rep)
	}
	if got, err := os.ReadFile(filepath.Clean(userLua)); err != nil || string(got) != "-- pack binds\n" {
		t.Errorf("user.lua = (%q, %v)", got, err)
	}
	// The pack lists packages; kaiki records the list and installs nothing.
	if got, err := os.ReadFile(filepath.Clean(filepath.Join(home, ".config", "kaiki", "pkg_user.lst"))); err != nil || string(got) != "neovim\nripgrep # search\n" {
		t.Errorf("pkg_user.lst = (%q, %v)", got, err)
	}
}

func TestRunCLIPackApplyBadGitURL(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	isolateThemeHome(t)
	missing := "file://" + filepath.Join(t.TempDir(), "missing")
	code, _, stderr := runPackCLI(t, "", false, "apply", "--dry-run", missing)
	if code != 1 || !strings.Contains(stderr, "clone") {
		t.Errorf("bad URL = (%d, %q), want exit 1 naming the clone", code, stderr)
	}
}

// Config packs and a theme repository's wallpaper packs both use pack.json;
// each command refuses the other's and names the right one.
func TestRunCLIPackAndThemeImportRefuseEachOthersPack(t *testing.T) {
	themeRepo := themeBaseRepo(t)
	isolateThemeHome(t)

	code, _, stderr := runPackCLI(t, "", false, "apply", "--dry-run", filepath.Join(themeRepo, "yomi"))
	if code != 2 || !strings.Contains(stderr, "kaiki theme import") {
		t.Errorf("pack apply of a wallpaper pack = (%d, %q), want exit 2 naming kaiki theme import", code, stderr)
	}

	configPack := strings.TrimPrefix(addonPackRepo(t), "file://")
	var stdout, errBuf bytes.Buffer
	code = app.RunCLI(context.Background(), []string{"theme", "import", "--dry-run", configPack}, &stdout, &errBuf)
	if code == 0 || !strings.Contains(errBuf.String(), "kaiki pack apply") {
		t.Errorf("theme import of a config pack = (%d, %q), want an error naming kaiki pack apply", code, errBuf.String())
	}
}

// A config the user wrote is kept next to itself before the pack replaces
// it, and both the plan and the result say where.
func TestRunCLIPackApplyReportsKeptUserFile(t *testing.T) {
	url := addonPackRepo(t)
	home := isolateThemeHome(t)
	userLua := filepath.Join(home, ".config", "hypr", "user.lua")
	mustWriteAppFile(t, userLua, "-- mine\n")

	_, plan, _ := runPackCLI(t, "", false, "apply", "--dry-run", url)
	if !strings.Contains(plan, "Would keep your previous "+userLua+" as "+userLua+".kaiki-backup") {
		t.Errorf("plan does not name the backup:\n%s", plan)
	}
	code, out, stderr := runPackCLI(t, "", false, "apply", "--yes", url)
	if code != 0 || !strings.Contains(out, "Kept your previous "+userLua+" as "+userLua+".kaiki-backup") {
		t.Errorf("apply = (%d, %q, %q), want the kept file named", code, out, stderr)
	}
	if got, err := os.ReadFile(filepath.Clean(userLua + ".kaiki-backup")); err != nil || string(got) != "-- mine\n" {
		t.Errorf("backup = (%q, %v)", got, err)
	}
}
