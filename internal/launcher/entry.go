package launcher

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
)

// entry is the part of a desktop entry a launcher needs (freedesktop.org
// Desktop Entry Specification 1.5).
type entry struct {
	id string
	// name is in the user's language, plain as the file has it without one.
	name, plain string
	// generic and keywords are only searched, in both languages.
	generic, keywords []string
	icon              string
	categories        []string
	argv              []string
	dir               string
	terminal          bool
	tryExec           string
	hidden            bool
	onlyIn, notIn     []string
}

var (
	errNoCommand     = errors.New("names no program")
	errUnclosedQuote = errors.New("a quote is not closed")
)

// program is the file name of the program the entry starts.
func (e entry) program() string {
	if len(e.argv) == 0 {
		return ""
	}
	return strings.ToLower(path.Base(e.argv[0]))
}

// shownIn reports whether the entry belongs in the menu of this desktop.
func (e entry) shownIn(desktops []string) bool {
	in := func(list []string) bool {
		return slices.ContainsFunc(list, func(d string) bool { return slices.Contains(desktops, d) })
	}
	return !e.hidden && !in(e.notIn) && (len(e.onlyIn) == 0 || in(e.onlyIn))
}

// readKeys reads the group [Desktop Entry]; the groups after it are actions.
func readKeys(r io.Reader, locales []string) (map[string]string, error) {
	keys := map[string]string{}
	inside := false
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20) // translated keyword lists run long
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || line[0] == '#':
		case line[0] == '[':
			if inside {
				return keys, nil
			}
			inside = line == "[Desktop Entry]"
		case inside:
			if key, value, ok := strings.Cut(line, "="); ok && wantedKey(key, locales) {
				keys[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}
	return keys, sc.Err()
}

// wantedKey passes over the translations nobody here reads: most of a file is
// those, and every entry is read each time the launcher opens.
func wantedKey(key string, locales []string) bool {
	_, locale, ok := strings.Cut(strings.TrimSpace(key), "[")
	return !ok || slices.Contains(locales, strings.TrimSuffix(locale, "]"))
}

// translated reads a key in the first of the locales that has it, or as it stands.
func translated(keys map[string]string, key string, locales []string) string {
	for _, l := range locales {
		if v := keys[key+"["+l+"]"]; v != "" {
			return unescape(v)
		}
	}
	return unescape(keys[key])
}

// inMenus reports whether the entry wants to be in any menu at all.
func inMenus(keys map[string]string) bool {
	return keys["Type"] == "Application" && keys["Name"] != "" && keys["NoDisplay"] != "true" && keys["Hidden"] != "true"
}

// parseEntry reads a desktop entry. locales are the suffixes of translated
// keys, the best first.
func parseEntry(id string, r io.Reader, locales []string) (entry, error) {
	keys, err := readKeys(r, locales)
	if err != nil {
		return entry{}, err
	}
	if !inMenus(keys) {
		// It still hides one of the same id in a later directory.
		return entry{id: id, hidden: true}, nil
	}
	e := entry{
		id: id, name: translated(keys, "Name", locales), plain: unescape(keys["Name"]),
		generic:    []string{unescape(keys["GenericName"]), translated(keys, "GenericName", locales)},
		keywords:   append(splitList(keys["Keywords"]), splitList(translated(keys, "Keywords", locales))...),
		icon:       unescape(keys["Icon"]),
		categories: splitList(keys["Categories"]),
		dir:        unescape(keys["Path"]),
		terminal:   keys["Terminal"] == "true",
		tryExec:    unescape(keys["TryExec"]),
		onlyIn:     splitList(keys["OnlyShowIn"]),
		notIn:      splitList(keys["NotShowIn"]),
	}
	argv, err := commandLine(unescape(keys["Exec"]))
	if err != nil {
		return entry{}, err
	}
	if e.argv = expandCodes(argv, e); len(e.argv) == 0 || e.argv[0] == "" {
		return entry{}, errNoCommand
	}
	return e, nil
}

// unescape undoes the escapes of a string value.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s // nearly every value, and a replacer is dear to make
	}
	return strings.NewReplacer(`\s`, " ", `\n`, "\n", `\t`, "\t", `\r`, "\r", `\\`, `\`).Replace(s)
}

func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ';' })
}

// Only double quotes quote, and inside them a backslash keeps the next character.
var (
	quotedPart = regexp.MustCompile(`(?s)"(?:[^"\\]|\\.)*"`)
	argument   = regexp.MustCompile(`(?s)(?:[^\s"]|"(?:[^"\\]|\\.)*")+`)
	escaped    = regexp.MustCompile(`(?s)\\(.)`)
	fieldCode  = regexp.MustCompile(`(?s)%.`)
)

// commandLine splits an Exec value into arguments.
func commandLine(s string) ([]string, error) {
	if strings.Contains(quotedPart.ReplaceAllString(s, ""), `"`) {
		return nil, fmt.Errorf("%w: %s", errUnclosedQuote, s)
	}
	args := argument.FindAllString(s, -1)
	for i, a := range args {
		args[i] = quotedPart.ReplaceAllStringFunc(a, func(q string) string {
			return escaped.ReplaceAllString(q[1:len(q)-1], "$1")
		})
	}
	return args, nil
}

// expandCodes replaces the field codes. There is no file to open, so those for
// files and addresses go, and an argument that was nothing else goes with them.
func expandCodes(argv []string, e entry) []string {
	out := make([]string, 0, len(argv))
	for _, arg := range argv {
		if arg == "%i" && e.icon != "" {
			out = append(out, "--icon", e.icon)
			continue
		}
		full := fieldCode.ReplaceAllStringFunc(arg, func(code string) string {
			switch code {
			case "%%":
				return "%"
			case "%c":
				return e.name
			}
			return ""
		})
		if full != "" || arg == "" {
			out = append(out, full)
		}
	}
	return out
}

// localeSuffixes lists the key suffixes for a locale such as
// "sr_RS.UTF-8@latin", in the order the specification looks them up.
func localeSuffixes(locale string) []string {
	rest, modifier, _ := strings.Cut(locale, "@")
	rest, _, _ = strings.Cut(rest, ".")
	lang, country, _ := strings.Cut(rest, "_")
	if lang == "" || lang == "C" || lang == "POSIX" {
		return nil
	}
	var out []string
	if country != "" && modifier != "" {
		out = append(out, lang+"_"+country+"@"+modifier)
	}
	if country != "" {
		out = append(out, lang+"_"+country)
	}
	if modifier != "" {
		out = append(out, lang+"@"+modifier)
	}
	return append(out, lang)
}
