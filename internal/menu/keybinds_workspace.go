package menu

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// digitFamily is what the binds of one collapsed row share. text is the author's
// description with its number cut out, so binds that say different things never
// share a row; offset is that number minus the digit, so a second bank
// (workspaces 11-20) stays apart from the first.
type digitFamily struct {
	press      pressID
	dispatcher string
	before     string
	after      string
	numbered   bool
	offset     int
}

type digitRun struct {
	first, last int
	label       bindLabel
}

var lastNumberRe = regexp.MustCompile(`^(.*?)(\d+)(\D*)$`)

// collectDigitRuns finds the runs of two or more neighbouring digit keys that do
// the same thing for a running number.
func collectDigitRuns(live []hypripc.Bind) map[digitFamily][]digitRun {
	digits := make(map[digitFamily][]int)
	labels := make(map[digitFamily]bindLabel)
	for _, b := range live {
		label := parseBindLabel(b.Description)
		family, digit, ok := parseDigitBind(b, label)
		if !ok || label.hidden {
			continue
		}
		if _, exists := labels[family]; !exists {
			labels[family] = label
		}
		digits[family] = append(digits[family], digit)
	}

	runs := make(map[digitFamily][]digitRun)
	for family, found := range digits {
		slices.Sort(found)
		for _, digit := range slices.Compact(found) {
			last := len(runs[family]) - 1
			if last >= 0 && runs[family][last].last == digit-1 {
				runs[family][last].last = digit
				continue
			}
			runs[family] = append(runs[family], digitRun{first: digit, last: digit, label: labels[family]})
		}
	}
	return runs
}

// digitRunOf returns the run a bind belongs to, if it is long enough to collapse.
func digitRunOf(b hypripc.Bind, runs map[digitFamily][]digitRun) (digitFamily, digitRun, bool) {
	family, digit, ok := parseDigitBind(b, parseBindLabel(b.Description))
	if !ok {
		return digitFamily{}, digitRun{}, false
	}
	for _, run := range runs[family] {
		if digit >= run.first && digit <= run.last && run.last > run.first {
			return family, run, true
		}
	}
	return digitFamily{}, digitRun{}, false
}

func collapsedDigitEntry(family digitFamily, run digitRun, b hypripc.Bind, names keyTable) KeybindEntry {
	numbers := fmt.Sprintf("%d-%d", run.first+family.offset, run.last+family.offset)
	action := family.before + numbers + family.after
	if !family.numbered {
		action = family.before + " (" + numbers + ")"
	}
	b.Key = digitKey(run.first) + "-" + digitKey(run.last)
	return newLiveEntry(b, run.label, action, CategoryWindows, names)
}

func parseDigitBind(b hypripc.Bind, label bindLabel) (digitFamily, int, bool) {
	disp := strings.ToLower(strings.TrimSpace(b.Dispatcher))
	if !isMoveToWorkspace(disp) && disp != "workspace" && disp != "focusworkspaceoncurrentmonitor" {
		return digitFamily{}, 0, false
	}
	key := strings.TrimSpace(b.Key)
	if !isDigitKey(key) {
		return digitFamily{}, 0, false
	}
	digit := digitPosition(key)
	press := pressOf(b)
	press.key = ""
	family := digitFamily{press: press, dispatcher: disp, before: label.text}
	number := b.Arg
	switch {
	case label.text != "":
		parts := lastNumberRe.FindStringSubmatch(label.text)
		if parts == nil {
			return family, digit, true
		}
		family.before, number, family.after, family.numbered = parts[1], parts[2], parts[3], true
	case isMoveToWorkspace(disp):
		family.before = "Move window to workspace"
	default:
		family.before = "Switch workspace"
	}
	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil {
		return digitFamily{}, 0, false
	}
	family.offset = n - digit
	return family, digit, true
}

func isMoveToWorkspace(dispatcher string) bool {
	return dispatcher == "movetoworkspace" || dispatcher == "movetoworkspacesilent"
}

// digitPosition is a digit's place on the keyboard row: 0 comes after 9.
func digitPosition(key string) int {
	if key == "0" {
		return 10
	}
	return int(key[0] - '0')
}

func digitKey(position int) string {
	return strconv.Itoa(position % 10)
}
