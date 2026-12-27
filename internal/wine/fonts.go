package wine

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
)

const (
	cjkFont     = "Noto Sans CJK JP"
	cjkMonoFont = "Noto Sans Mono CJK JP"
)

// fontStep names fonts for the Windows ones that Wine does not ship. Without
// them Japanese is empty boxes: Wine looks for its fallbacks under their Windows
// names. Wine uses a replacement only while the font itself is missing, so fonts
// the user installs later win.
func (s *Service) fontStep() Step {
	path := filepath.Join(s.deps.Prefix, "kaiki-fonts.reg")
	step := s.wine("Fonts for Japanese and other scripts", "wine", "reg", "import", `Z:`+strings.ReplaceAll(path, "/", `\`))
	importFile := step.run
	step.run = func(ctx context.Context) error {
		if err := atomicfile.Write(path, []byte(fontReplacements()), 0o600); err != nil {
			return err
		}
		defer func() { _ = os.Remove(path) }()
		return importFile(ctx)
	}
	return step
}

func fontReplacements() string {
	var b strings.Builder
	b.WriteString("REGEDIT4\r\n\r\n[HKEY_CURRENT_USER\\Software\\Wine\\Fonts\\Replacements]\r\n")
	for _, group := range []struct {
		font    string
		windows []string
	}{
		{cjkFont, []string{"MS UI Gothic", "MS PGothic", "Meiryo", "Meiryo UI", "Yu Gothic", "Yu Gothic UI", "Segoe UI"}},
		{cjkMonoFont, []string{"MS Gothic", "Lucida Console", "Consolas", "Courier New"}},
	} {
		for _, name := range group.windows {
			b.WriteString(`"` + name + `"="` + group.font + "\"\r\n")
		}
	}
	return b.String()
}
