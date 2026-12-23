package deploy_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// The theme engine writes qt5ct.conf and qt6ct.conf, and Qt reads them only when the
// platform theme is one of the two. Both plugins answer to the name "qt6ct".
func TestDefaultHyprlandSelectsTheQtPlatformTheme(t *testing.T) {
	got := readStr(t, filepath.Join("..", "..", "configs", "defaults", "hypr", "hyprland.lua"))
	if want := `hl.env("QT_QPA_PLATFORMTHEME", "qt6ct")`; !strings.Contains(got, want) {
		t.Errorf("the default hyprland.lua does not contain %s", want)
	}
}
