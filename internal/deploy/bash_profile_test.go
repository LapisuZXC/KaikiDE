package deploy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// bash reads only the first of ~/.bash_profile, ~/.bash_login and ~/.profile,
// so a new ~/.bash_profile must hand over to the file it hides.
func TestAutostartKeepsWhatBashReadBefore(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	all := map[string]string{".bash_login": "echo login\n", ".profile": "echo profile\n", ".bashrc": "echo bashrc\n"}
	uwsm := "# >>> kaiki uwsm >>>\nold\n# <<< kaiki uwsm <<<\n"
	cases := map[string]struct {
		files   []string
		profile string
		want    string
	}{
		"bash_login wins over profile": {files: []string{".bash_login", ".profile", ".bashrc"}, want: "login\n"},
		"profile":                      {files: []string{".profile", ".bashrc"}, want: "profile\n"},
		"only bashrc":                  {files: []string{".bashrc"}, want: "bashrc\n"},
		"nothing":                      {want: ""},
		"a file an older KaikiDE created with the block alone": {files: []string{".profile"}, profile: uwsm, want: "profile\n"},
		"the user's own file": {files: []string{".profile"}, profile: "echo mine\n", want: "mine\n"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, cfg := newDefaultsService(t)
			home := filepath.Dir(cfg)
			for _, f := range tc.files {
				mustWriteFile(t, filepath.Join(home, f), all[f])
			}
			if tc.profile != "" {
				mustWriteFile(t, filepath.Join(home, ".bash_profile"), tc.profile)
			}
			for range 2 { // the second run finds the file it created
				if _, err := svc.Apply(t.Context(), deploy.ApplyOptions{Autostart: true, SkipSystemd: true}); err != nil {
					t.Fatal(err)
				}
				cmd := exec.CommandContext(t.Context(), bash, "--norc", filepath.Join(home, ".bash_profile")) //nolint:gosec // G204: a fixed shell on a file this test wrote.
				cmd.Env = []string{"HOME=" + home, "PATH=" + t.TempDir()}
				out, err := cmd.CombinedOutput()
				if err != nil || string(out) != tc.want {
					t.Errorf(".bash_profile printed (%q, %v), want %q", out, err, tc.want)
				}
			}
		})
	}
}

func TestAutostartPlanSaysTheFileIsCreatedAndRollbackRemovesIt(t *testing.T) {
	t.Parallel()
	svc, cfg := newDefaultsService(t)
	path := filepath.Join(filepath.Dir(cfg), ".bash_profile")
	detail := func(dry bool) string {
		t.Helper()
		rep, err := svc.Apply(t.Context(), deploy.ApplyOptions{Autostart: true, SkipSystemd: true, DryRun: dry})
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range rep.Actions {
			if a.Name == "bash-profile" {
				return a.Detail
			}
		}
		t.Fatal("no bash-profile action")
		return ""
	}
	if got := detail(true); !strings.Contains(got, "new file") {
		t.Errorf("plan detail = %q, want it to say the file is new", got)
	}
	if got := detail(false); !strings.Contains(got, "new file") {
		t.Errorf("report detail = %q, want it to say the file is new", got)
	}
	if got := detail(true); got != "" {
		t.Errorf("detail for an existing file = %q, want none", got)
	}
	if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("rollback left .bash_profile (err=%v)", err)
	}
}
