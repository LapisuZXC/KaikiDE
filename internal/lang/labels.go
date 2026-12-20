package lang

import (
	"bufio"
	"io"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// DefaultLayoutList is where xkeyboard-config lists layout names.
const DefaultLayoutList = "/usr/share/X11/xkb/rules/evdev.lst"

// layoutLabel is the short button text of an xkb layout. Layout codes are mostly
// countries; the few that differ from the language people expect are mapped.
func layoutLabel(code string) string {
	switch code {
	case "us", "gb":
		return "EN"
	case "jp":
		return "JP"
	default:
		return strings.ToUpper(code)
	}
}

// methodLabel is the short button text of an fcitx method, from its language.
func methodLabel(m dbus.FcitxInputMethod) string {
	lang, _, _ := strings.Cut(m.Language, "_")
	switch lang {
	case "":
		return strings.ToUpper(m.Label)
	case "en":
		return "EN"
	case "ja":
		return "JP"
	case "uk":
		return "UA"
	case "ko":
		return "KR"
	default:
		return strings.ToUpper(lang)
	}
}

func (s *Service) layoutName(l layout, active bool, activeKeymap string) string {
	if name := s.deps.LayoutNames[l.key()]; name != "" {
		return name
	}
	if active && activeKeymap != "" {
		return activeKeymap
	}
	return l.key()
}

// ParseLayoutNames reads xkeyboard-config's evdev.lst: "us" and "ru(phonetic)"
// to their names. A missing or odd file only costs the menu its long names.
func ParseLayoutNames(r io.Reader) map[string]string {
	names := map[string]string{}
	section := ""
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "!") {
			section = strings.TrimSpace(strings.TrimPrefix(line, "!"))
			continue
		}
		key, desc, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		desc = strings.TrimSpace(desc)
		switch section {
		case "layout":
			names[key] = desc
		case "variant":
			// "phonetic        ru: Russian (phonetic)"
			if code, name, ok := strings.Cut(desc, ": "); ok {
				names[code+"("+key+")"] = name
			}
		}
	}
	return names
}
