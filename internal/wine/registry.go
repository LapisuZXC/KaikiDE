package wine

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const driversKey = `HKCU\Software\Wine\Drivers`

// settings reads the display driver order and the DPI from user.reg, so a value
// the user set in winecfg shows too, and no Wine process has to start for it.
func (s *Service) settings() (driver string, dpi int) {
	raw, err := os.ReadFile(filepath.Join(s.deps.Prefix, "user.reg"))
	if err != nil {
		return "", 0
	}
	text := string(raw)
	driver = strings.Trim(regValue(text, `Software\\Wine\\Drivers`, "Graphics"), `"`)
	if hex, ok := strings.CutPrefix(regValue(text, `Control Panel\\Desktop`, "LogPixels"), "dword:"); ok {
		if n, err := strconv.ParseInt(hex, 16, 32); err == nil {
			dpi = int(n)
		}
	}
	return driver, dpi
}

// regValue finds a value in a registry file. Keys are written with doubled
// backslashes there, and end in a time stamp.
func regValue(text, key, name string) string {
	inKey := false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inKey = strings.HasPrefix(line, "["+key+"]")
			continue
		}
		if value, ok := strings.CutPrefix(line, `"`+name+`"=`); ok && inKey {
			return value
		}
	}
	return ""
}
