package notify

import "encoding/json"

const (
	// stateHistoryMax bounds the history inside a State on the socket. A
	// line there is at most 1 MiB; the rest is room for the rules.
	stateHistoryMax = 900 << 10
	// stateEntryMax is what one notification is cut to when the history does
	// not fit whole. HistoryLimit entries of this size always do.
	stateEntryMax = 4096
)

// Fit returns the state with its history cut to what one line of the socket
// carries. The newest notifications stay whole for as long as every older one
// still has stateEntryMax left; an ordinary history is not touched at all.
func (st State) Fit() State {
	left := stateHistoryMax
	history := make([]Notification, 0, len(st.History))
	for i, n := range st.History {
		older := (len(st.History) - i - 1) * (stateEntryMax + 1)
		size := n.wireSize()
		if size > left-older {
			n = n.shortened()
			size = n.wireSize()
		}
		left -= size + 1 // the comma
		history = append(history, n)
	}
	st.History = history
	return st
}

// measured prepares what Fit needs of a notification: its size, and the cut
// form of one too large for a full state. Encoding a notification to measure it
// and rebuilding the rich text of a cut body are slow, and a state goes out on
// every change: so both are done once, on arrival.
func (n Notification) measured() Notification {
	n.size = unreadSize(n)
	if n.size > stateEntryMax {
		short := n.cutTo(stateEntryMax)
		short.size = unreadSize(short)
		n.short = &short
	}
	return n
}

func (n Notification) wireSize() int {
	if n.size == 0 {
		return jsonSize(n)
	}
	return n.size
}

// unreadSize holds for the notification's whole life: "read" turns from false
// to true later, which is shorter.
func unreadSize(n Notification) int {
	n.Read = false
	return jsonSize(n)
}

func (n Notification) shortened() Notification {
	if n.short == nil {
		return n
	}
	short := n.short.clone()
	short.Read = n.Read
	return short
}

// jsonSize measures what a notification takes on the wire: escaping can make
// text six times as long, so its own length says little.
func jsonSize(n Notification) int {
	raw, err := json.Marshal(n)
	if err != nil { // only a time out of JSON's range, which now() is not
		return 0
	}
	return len(raw)
}

// cutTo shortens a notification until it takes at most limit bytes, the
// body first. What is left when all of it is cut, two short app names and
// the numbers, is always below stateEntryMax.
func (n Notification) cutTo(limit int) Notification {
	limit-- // "read" may turn from true to false later
	for size := jsonSize(n); size > limit; size = jsonSize(n) {
		switch {
		case n.Body != "":
			// In proportion first: that is one or two steps for most text.
			n.Body = clip(n.Body, min(len(n.Body)*3/4, len(n.Body)*limit/size))
			n.BodyHTML = BodyHTML(n.Body)
		case n.ReplyPlaceholder != "":
			n.ReplyPlaceholder = ""
		case n.Summary != "":
			n.Summary = clip(n.Summary, len(n.Summary)*3/4)
		case n.AppIcon != "" || n.Image != "":
			n.AppIcon, n.Image = "", ""
		case len(n.Actions) > 0:
			n.Actions = nil
		default:
			return n
		}
	}
	return n
}

// Limits on a sender's buttons and image path. No popup shows this many
// buttons; a longer path than PATH_MAX is no file.
const (
	maxActions     = 16
	maxActionBytes = 256
	maxPathBytes   = 4096
)

// boundActions keeps the buttons a popup can show. An action's id goes back
// to the sender as it is, so one too long is dropped rather than cut.
func boundActions(in []Action) []Action {
	var out []Action
	for _, a := range in {
		if len(out) == maxActions {
			break
		}
		if len(a.ID) <= maxActionBytes {
			out = append(out, Action{ID: a.ID, Label: clip(a.Label, maxActionBytes)})
		}
	}
	return out
}

func boundPath(path string) string {
	if len(path) > maxPathBytes {
		return ""
	}
	return path
}
