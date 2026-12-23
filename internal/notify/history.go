package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

const (
	// HistoryMaxAge is how long a notification is kept on disk.
	HistoryMaxAge = 7 * 24 * time.Hour
	// historyEntryMax bounds one stored notification, so a sender's huge body
	// cannot grow the file: 200 entries stay under about 1 MB.
	historyEntryMax = 4096
	historyVersion  = 1
)

// ErrHistoryFormat is a history file this version cannot read.
var ErrHistoryFormat = errors.New("unsupported history file")

// storedNotification is what outlives a session: the text. Images live in
// the runtime dir and go with it; actions and replies need a sender that is
// gone after a restart.
type storedNotification struct {
	ID      uint32    `json:"id"`
	App     string    `json:"app"`
	AppName string    `json:"app_name"`
	AppIcon string    `json:"app_icon,omitempty"`
	Summary string    `json:"summary"`
	Body    string    `json:"body,omitempty"`
	Urgency Urgency   `json:"urgency"`
	Time    time.Time `json:"time"`
	Read    bool      `json:"read"`
}

type historyFile struct {
	Version int                  `json:"version"`
	History []storedNotification `json:"history"`
}

// EncodeHistory writes the history (newest first) for the disk: at most
// HistoryLimit entries younger than HistoryMaxAge, each cut to about 4 KB.
func EncodeHistory(ns []Notification, now time.Time) ([]byte, error) {
	f := historyFile{Version: historyVersion, History: []storedNotification{}}
	for _, n := range ns {
		if n.Transient || n.Muted || now.Sub(n.Time) > HistoryMaxAge {
			continue
		}
		if len(f.History) == HistoryLimit {
			break
		}
		sn, err := fitEntry(storedNotification{
			ID: n.ID, App: n.App, AppName: n.AppName, AppIcon: n.AppIcon,
			Summary: n.Summary, Body: n.Body, Urgency: n.Urgency, Time: n.Time, Read: n.Read,
		})
		if err != nil {
			return nil, err
		}
		f.History = append(f.History, sn)
	}
	return json.Marshal(f)
}

// fitEntry shortens the body, then the summary, until the entry fits.
func fitEntry(sn storedNotification) (storedNotification, error) {
	for {
		raw, err := json.Marshal(sn)
		if err != nil {
			return sn, err
		}
		over := len(raw) - historyEntryMax
		if over <= 0 {
			return sn, nil
		}
		switch {
		case sn.Body != "":
			sn.Body = cutText(sn.Body, over)
		case sn.Summary != "":
			sn.Summary = cutText(sn.Summary, over)
		case sn.AppIcon != "":
			sn.AppIcon = ""
		case sn.AppName != "" || sn.App != "":
			// Only the app fields are left; a sender this odd is not kept whole.
			sn.AppName, sn.App = cutText(sn.AppName, over), cutText(sn.App, over)
		default:
			return sn, fmt.Errorf("%w: entry %d cannot fit", ErrHistoryFormat, sn.ID)
		}
	}
}

// cutText drops at least `over` bytes (JSON escaping may count more) from the
// end of s on a rune boundary and marks the cut.
func cutText(s string, over int) string {
	const mark = "…"
	keep := len(s) - over - len(mark)
	if keep <= 0 {
		return ""
	}
	for keep > 0 && !utf8.RuneStart(s[keep]) {
		keep--
	}
	return s[:keep] + mark
}

// DecodeHistory reads a history file, dropping what aged out since it was
// written.
func DecodeHistory(raw []byte, now time.Time) ([]Notification, error) {
	var f historyFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrHistoryFormat, err)
	}
	if f.Version != historyVersion {
		return nil, fmt.Errorf("%w: version %d", ErrHistoryFormat, f.Version)
	}
	out := make([]Notification, 0, len(f.History))
	for _, sn := range f.History {
		if now.Sub(sn.Time) > HistoryMaxAge || sn.ID == 0 {
			continue
		}
		if sn.Urgency == "" {
			sn.Urgency = UrgencyNormal
		}
		out = append(out, Notification{
			ID: sn.ID, App: sn.App, AppName: sn.AppName, AppIcon: sn.AppIcon,
			Summary: sn.Summary, Body: sn.Body, BodyHTML: BodyHTML(sn.Body), Urgency: sn.Urgency,
			ExpireMS: -1, Time: sn.Time, Read: sn.Read,
		})
		if len(out) == HistoryLimit {
			break
		}
	}
	return out, nil
}

// Restore puts a previous session's history after whatever is already kept,
// and moves the id counter past it so a new notification never takes a
// restored id.
func (s *Store) Restore(ns []Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range ns {
		if s.indexOf(n.ID) >= 0 || len(s.history) == HistoryLimit {
			continue
		}
		s.history = append(s.history, n.clone().withShort())
		s.nextID = max(s.nextID, n.ID)
	}
}
