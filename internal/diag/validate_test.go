package diag_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
)

var (
	errFakeThemeDir = errors.New("theme dir corrupt")
	errFakeHyprDown = errors.New("hypr unavailable")
)

type fakeThemeValidator struct {
	checks []diag.ThemeCheck
	err    error
}

func (f fakeThemeValidator) ValidateAll() ([]diag.ThemeCheck, error) {
	return f.checks, f.err
}

func TestValidateChecksThemesJSONCAndHyprErrors(t *testing.T) {
	t.Parallel()

	cfgDir := t.TempDir()
	waybarDir := filepath.Join(cfgDir, "waybar")
	if err := os.MkdirAll(waybarDir, 0o750); err != nil {
		t.Fatalf("mkdir waybar: %v", err)
	}
	jsonc := `// leading comment
{
  /* block comment */
  "layer": "top", // inline comment
  "url": "https://example.com/a//b",
  "modules": ["clock",],
}
`
	if err := os.WriteFile(filepath.Join(waybarDir, "config.jsonc"), []byte(jsonc), 0o600); err != nil {
		t.Fatalf("write config.jsonc: %v", err)
	}

	okSvc := diag.New(diag.Deps{
		Themes:    fakeThemeValidator{checks: []diag.ThemeCheck{{ID: "orchid", Valid: true}}},
		ConfigDir: cfgDir,
		Hypr:      &fakeHypr{},
	})
	rep := okSvc.Validate(context.Background())
	if !rep.OK || len(rep.Steps) != 3 {
		t.Fatalf("ok Validate = %+v, want OK with 3 steps", rep)
	}

	badSvc := diag.New(diag.Deps{
		Themes:    fakeThemeValidator{checks: []diag.ThemeCheck{{ID: "bad", Valid: false, Errors: []string{"low contrast"}}}},
		ConfigDir: cfgDir,
		Hypr:      &fakeHypr{configErrors: []string{"bad lua"}},
	})
	badRep := badSvc.Validate(context.Background())
	if badRep.OK {
		t.Errorf("bad Validate unexpectedly OK: %+v", badRep)
	}
}

func TestValidateHandlesInvalidJSONCAndAdapterErrors(t *testing.T) {
	t.Parallel()

	cfgDir := t.TempDir()
	ffDir := filepath.Join(cfgDir, "fastfetch")
	if err := os.MkdirAll(ffDir, 0o750); err != nil {
		t.Fatalf("mkdir fastfetch: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ffDir, "config.jsonc"), []byte(`{"broken": ]}`), 0o600); err != nil {
		t.Fatalf("write bad jsonc: %v", err)
	}

	svc := diag.New(diag.Deps{
		Themes:    fakeThemeValidator{err: errFakeThemeDir},
		ConfigDir: cfgDir,
		Hypr:      &fakeHypr{configErr: errFakeHyprDown},
	})
	rep := svc.Validate(context.Background())
	if rep.OK || len(rep.Steps) != 3 {
		t.Fatalf("Validate = %+v, want failure across 3 steps", rep)
	}
	for _, st := range rep.Steps {
		if st.OK {
			t.Errorf("step %q unexpectedly OK", st.Name)
		}
	}
}
