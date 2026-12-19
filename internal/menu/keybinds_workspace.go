package menu

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

type wsGroupKey struct {
	modmask int
	move    bool
}

type wsGroupStats struct {
	minWS      int
	maxWS      int
	count      int
	dispatcher string
	label      bindLabel
}

func collectWorkspaceGroups(live []hypripc.Bind) map[wsGroupKey]*wsGroupStats {
	groups := make(map[wsGroupKey]*wsGroupStats)
	seen := make(map[string]struct{})
	for _, b := range live {
		key, wsNum, ok := parseWorkspaceDigitBind(b)
		if !ok || parseBindLabel(b.Description).hidden {
			continue
		}
		dedup := fmt.Sprintf("%d:%t:%d", key.modmask, key.move, wsNum)
		if _, dup := seen[dedup]; dup {
			continue
		}
		seen[dedup] = struct{}{}
		st, exists := groups[key]
		if !exists {
			groups[key] = &wsGroupStats{minWS: wsNum, maxWS: wsNum, count: 1, dispatcher: b.Dispatcher, label: parseBindLabel(b.Description)}
			continue
		}
		st.count++
		if wsNum < st.minWS {
			st.minWS = wsNum
		}
		if wsNum > st.maxWS {
			st.maxWS = wsNum
		}
	}
	return groups
}

func collapsedWorkspaceEntry(key wsGroupKey, st *wsGroupStats) KeybindEntry {
	keyRange := fmt.Sprintf("%d-%d", st.minWS, st.maxWS)
	if st.minWS == 1 && st.maxWS == 10 {
		keyRange = "1-0"
	}
	action := fmt.Sprintf("Switch workspace (%d-%d)", st.minWS, st.maxWS)
	if key.move {
		action = fmt.Sprintf("Move window to workspace (%d-%d)", st.minWS, st.maxWS)
	}
	return withGroup(KeybindEntry{
		Keys:       NormalizeCombo(key.modmask, keyRange),
		Action:     action,
		Category:   CategoryWindows,
		Dispatcher: st.dispatcher,
		Source:     "live",
	}, st.label)
}

func parseWorkspaceDigitBind(b hypripc.Bind) (wsGroupKey, int, bool) {
	disp := strings.ToLower(strings.TrimSpace(b.Dispatcher))
	var move bool
	switch disp {
	case "workspace", "focusworkspaceoncurrentmonitor":
		move = false
	case "movetoworkspace", "movetoworkspacesilent":
		move = true
	default:
		return wsGroupKey{}, 0, false
	}
	trimmedKey := strings.TrimSpace(b.Key)
	if len(trimmedKey) != 1 || trimmedKey[0] < '0' || trimmedKey[0] > '9' {
		return wsGroupKey{}, 0, false
	}
	wsNum, err := strconv.Atoi(strings.TrimSpace(b.Arg))
	if err != nil || wsNum < 1 || wsNum > 10 {
		return wsGroupKey{}, 0, false
	}
	return wsGroupKey{modmask: b.Modmask, move: move}, wsNum, true
}
