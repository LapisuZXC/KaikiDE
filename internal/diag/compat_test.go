package diag_test

import (
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
)

func TestHyprCompat(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tag  string
		want diag.Compat
	}{
		{"v0.57.2", diag.CompatOK},
		{"v0.57.0", diag.CompatOK},
		{"0.57.1", diag.CompatOK},
		{"v0.56.9", diag.CompatTooOld},
		{"v0.48.0", diag.CompatTooOld},
		{"v0.58.0", diag.CompatNewer},
		{"v1.0.0", diag.CompatNewer},
		{"v0.57.2-b", diag.CompatOK},
		{"", diag.CompatUnknown},
		{"git-abc", diag.CompatUnknown},
	} {
		if got := diag.HyprCompat(tc.tag); got != tc.want {
			t.Errorf("HyprCompat(%q) = %q, want %q", tc.tag, got, tc.want)
		}
	}
}
