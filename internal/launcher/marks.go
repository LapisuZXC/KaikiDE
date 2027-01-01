package launcher

import (
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// MarkSize is the number of rows and of cells in a row of a mark.
const MarkSize = 11

// fallbackMark is for an application no other mark fits.
const fallbackMark = "window"

// Mark is a drawing of an application: one number a row, the left cell in the
// highest of its MarkSize bits. The shell hands the rows to the shader as they are.
type Mark [MarkSize]uint16

// The marks are drawn by hand in the cells the eye itself is made of. Icons
// scaled down to eleven cells by a program were tried: most became blots.
//
//go:embed marks.txt
var markSheet string

var errBadMark = errors.New("not a mark")

// parseSheet reads the drawings: blocks of a line with names and MarkSize rows
// with the marks side by side.
func parseSheet(sheet string) (map[string]Mark, error) {
	marks := map[string]Mark{}
	for block := range strings.SplitSeq(strings.TrimSpace(sheet), "\n\n") {
		lines := strings.Split(block, "\n")
		for i, name := range strings.Fields(lines[0]) {
			m, err := parseMark(column(lines[1:], i))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			marks[name] = m
		}
	}
	return marks, nil
}

// column is the i-th mark of a block; a row without one is left empty.
func column(lines []string, i int) []string {
	rows := make([]string, len(lines))
	for y, line := range lines {
		if cells := strings.Fields(line); i < len(cells) {
			rows[y] = cells[i]
		}
	}
	return rows
}

// parseMark reads a drawing: MarkSize rows of MarkSize cells, "#" drawn and "." not.
func parseMark(rows []string) (Mark, error) {
	var m Mark
	if len(rows) != MarkSize {
		return m, fmt.Errorf("%w: %d rows, want %d", errBadMark, len(rows), MarkSize)
	}
	for y, row := range rows {
		if len(row) != MarkSize || strings.Trim(row, ".#") != "" {
			return m, fmt.Errorf("%w: row %d is %q, want %d of \".\" and \"#\"", errBadMark, y+1, row, MarkSize)
		}
		for _, c := range row {
			m[y] <<= 1
			if c == '#' {
				m[y] |= 1
			}
		}
	}
	return m, nil
}

// kind is what the category of an application says: its mark, unless it has one of
// its own, and the place of such applications before the user has any say.
type kind struct {
	category string
	mark     string
	rank     int
}

// catalog is what is known of applications and how they are drawn.
type catalog struct {
	marks map[string]Mark
	known map[string]string
	kinds []kind
}

func newCatalog() (catalog, error) {
	marks, err := parseSheet(markSheet)
	return catalog{marks: marks, known: knownMarks(), kinds: kinds()}, err
}

// knownMarks gives an application a mark of its own. A word is looked for in what
// identifies the entry: its id, the last part of a reverse-DNS id, its icon and its program.
func knownMarks() map[string]string {
	return map[string]string{
		"firefox": "fox", "librewolf": "fox", "zen": "globe", "zen-browser": "globe",
		"kitty": "prompt", "alacritty": "prompt", "foot": "prompt", "ghostty": "prompt", "wezterm": "prompt", "konsole": "prompt",
		"spotify": "note", "amberol": "note", "rhythmbox": "note", "elisa": "note", "audacity": "microphone",
		"thunderbird": "mail", "geary": "mail", "evolution": "mail",
		"code": "code", "code-oss": "code", "visual-studio-code": "code", "vscodium": "code", "zed": "code", "nvim": "compose", "vim": "compose",
		"steam": "steam", "lutris": "trophy", "heroic": "trophy", "winetricks": "windows", "wine": "windows", "bottles": "windows",
		"telegram": "plane", "telegram-desktop": "plane", "org.telegram.desktop": "plane", "discord": "discord", "vesktop": "discord", "signal-desktop": "chat", "element": "chat",
		"zoom": "phone", "obs": "camcorder", "com.obsproject.studio": "camcorder", "mpv": "film", "qv4l2": "camera", "qvidcap": "camera", "vlc": "film", "haruna": "film",
		"gimp": "brush", "krita": "pencil", "inkscape": "drop", "blender": "cube", "freecad": "cube",
		"libreoffice-writer": "document", "libreoffice-calc": "sheet", "libreoffice-impress": "slides", "libreoffice-math": "calculator",
		"libreoffice-base": "database", "libreoffice-draw": "drop", "dbeaver": "database", "docker-desktop": "boxes",
		"obsidian": "notepad", "foliate": "book", "kaiki-reader": "book", "calibre": "book", "okular": "pdf", "evince": "pdf", "zathura": "pdf",
		"htop": "chart", "btop": "chart", "nvtop": "chart", "missioncenter": "chart", "blueman-manager": "bluetooth", "blueman": "bluetooth",
		"pavucontrol": "speaker", "nm-connection-editor": "wifi", "qbittorrent": "download", "transmission-gtk": "download",
		"keepassxc": "key", "bitwarden": "key", "seahorse": "key", "virt-manager": "monitor", "gparted": "disk",
	}
}

// kinds lists the categories, the more telling ones first: an entry names several,
// in no particular order.
func kinds() []kind {
	return []kind{
		{"WebBrowser", "globe", 0},
		{"TerminalEmulator", "prompt", 1},
		{"FileManager", "folder", 2},
		{"IDE", "code", 3},
		{"TextEditor", "compose", 3},
		{"InstantMessaging", "chat", 4},
		{"Chat", "chat", 4},
		{"Email", "mail", 4},
		{"VideoConference", "phone", 4},
		{"Telephony", "phone", 4},
		{"Calendar", "calendar", 7},
		{"Calculator", "calculator", 10},
		{"Clock", "clock", 10},
		{"Maps", "pin", 10},
		{"ContactManagement", "person", 7},
		{"Dictionary", "translate", 10},
		{"Translation", "translate", 9},
		{"WordProcessor", "document", 7},
		{"Spreadsheet", "sheet", 7},
		{"Presentation", "slides", 7},
		{"Database", "database", 9},
		{"Viewer", "picture", 6},
		{"3DGraphics", "cube", 6},
		{"Photography", "camera", 6},
		{"Scanning", "barcode", 6},
		{"Recorder", "microphone", 5},
		{"Mixer", "speaker", 11},
		{"Player", "film", 5},
		{"Music", "note", 5},
		{"TV", "television", 5},
		{"P2P", "download", 8},
		{"FileTransfer", "download", 8},
		{"News", "bookmark", 8},
		{"RemoteAccess", "monitor", 8},
		{"Emulator", "monitor", 8},
		{"RevisionControl", "branch", 9},
		{"Debugger", "bug", 9},
		{"Archiving", "archive", 10},
		{"Compression", "archive", 10},
		{"Monitor", "chart", 12},
		{"Filesystem", "disk", 12},
		{"Printing", "printer", 11},
		{"PackageManager", "boxes", 12},
		{"Game", "gamepad", 8},
		{"AudioVideo", "headphones", 6},
		{"Audio", "headphones", 5},
		{"Video", "film", 5},
		{"Graphics", "picture", 6},
		{"Office", "document", 7},
		{"Network", "cloud", 8},
		{"Education", "book", 9},
		{"Science", "book", 9},
		{"Development", "code", 9},
		{"Settings", "gear", 11},
		{"System", "monitor", 12},
		{"Utility", "window", 10},
	}
}

// lastRank is the place of an application that names no known category.
const lastRank = 13

// drawing picks the mark of an entry by name and its rank.
func (c catalog) drawing(e entry) (mark string, rank int) {
	mark, rank = fallbackMark, lastRank
	for _, k := range c.kinds {
		if slices.Contains(e.categories, k.category) {
			mark, rank = k.mark, k.rank
			break
		}
	}
	id := strings.ToLower(e.id)
	for _, word := range []string{id, id[strings.LastIndex(id, ".")+1:], strings.ToLower(e.icon), e.program()} {
		if own, ok := c.known[word]; ok {
			return own, rank
		}
	}
	return mark, rank
}
