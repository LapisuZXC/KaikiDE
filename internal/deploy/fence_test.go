package deploy_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// With one marker of the block gone, where the block ends is a guess, and a wrong
// guess deletes the user's lines. So the file is named and nothing is written.
func TestApplyRefusesDamagedFence(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		file, content string
		opts          deploy.ApplyOptions
		line          string
	}{
		"begin without end": {
			".bashrc", "alias a=1\n# >>> kaiki shell >>>\nold\nalias b=2\n",
			deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}}, ".bashrc:2",
		},
		"end without begin": {
			".bashrc", "alias a=1\nold\n# <<< kaiki shell <<<\nalias b=2\n",
			deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}}, ".bashrc:3",
		},
		"orphan begin before a whole block": {
			".bashrc", "# >>> kaiki shell >>>\nalias b=2\n# >>> kaiki shell >>>\nx\n# <<< kaiki shell <<<\n",
			deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}}, ".bashrc:1",
		},
		"orphan end after a whole block": {
			".bashrc", "# >>> kaiki shell >>>\nx\n# <<< kaiki shell <<<\nalias b=2\n# <<< kaiki shell <<<\n",
			deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}}, ".bashrc:5",
		},
		"the autostart block": {
			".bash_profile", "# >>> kaiki uwsm >>>\nexport A=1\n",
			deploy.ApplyOptions{Autostart: true}, ".bash_profile:1",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := newDefaultsService(t)
			path := filepath.Join(filepath.Dir(cfg), tc.file)
			mustWriteFile(t, path, tc.content)
			tc.opts.SkipOMB, tc.opts.SkipSystemd = true, true
			for _, dry := range []bool{true, false, false} {
				tc.opts.DryRun = dry
				_, err := svc.Apply(t.Context(), tc.opts)
				if !errors.Is(err, deploy.ErrDamagedFence) || !strings.Contains(err.Error(), tc.line) {
					t.Fatalf("Apply(dry=%v) err = %v, want ErrDamagedFence naming %s", dry, err, tc.line)
				}
			}
			if got := readStr(t, path); got != tc.content {
				t.Errorf("%s changed to %q", tc.file, got)
			}
			if _, err := os.Stat(cfg); !os.IsNotExist(err) {
				t.Errorf("a refused apply wrote into %s (err=%v)", cfg, err)
			}
		})
	}
}

// An rc file whose step was not asked for is not read for a decision either.
func TestDamagedFenceDoesNotStopAnApplyThatLeavesTheFileAlone(t *testing.T) {
	t.Parallel()
	svc, cfg := newDefaultsService(t)
	mustWriteFile(t, filepath.Join(filepath.Dir(cfg), ".bashrc"), "# >>> kaiki shell >>>\n")
	if _, err := svc.Apply(t.Context(), deploy.ApplyOptions{SkipSystemd: true}); err != nil {
		t.Fatal(err)
	}
}
