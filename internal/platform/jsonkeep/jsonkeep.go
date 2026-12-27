// Package jsonkeep writes a settings file back without losing the keys this
// version of KaikiDE does not know: a newer one, or the user, put them there.
package jsonkeep

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Merge returns after, indented, with the keys of raw that known lacks. raw is
// the file as it was; known is what this version read from it, and after is what
// it is to hold now, both encoded. Objects are compared key by key, at any depth.
// With nothing to keep, after comes back as it is.
func Merge(raw, known, after []byte) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return after, nil
	}
	merged, kept := merge(raw, known, after)
	if !kept {
		return after, nil
	}
	var out bytes.Buffer
	if err := json.Indent(&out, merged, "", "  "); err != nil {
		return nil, fmt.Errorf("indent settings: %w", err)
	}
	return out.Bytes(), nil
}

// merge puts the unknown keys of raw into after, and says whether there were any.
func merge(raw, known, after []byte) (out []byte, kept bool) {
	was, knew, now := object(raw), object(known), object(after)
	if was == nil || now == nil {
		return after, false
	}
	for key, value := range was {
		knownKey, read := find(knew, key)
		nowKey, set := find(now, key)
		switch {
		case !read && !set:
			now[key], kept = value, true
		case read && set: // set but not read is new, read but not set was removed
			inner, innerKept := merge(value, knew[knownKey], now[nowKey])
			now[nowKey], kept = inner, kept || innerKept
		}
	}
	out, err := json.Marshal(now)
	return out, kept && err == nil // it was decoded a moment ago
}

// object is nil for anything but a JSON object.
func object(raw []byte) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// find looks a key up as encoding/json does, which ignores its case.
func find(m map[string]json.RawMessage, key string) (string, bool) {
	if _, ok := m[key]; ok {
		return key, true
	}
	for k := range m {
		if strings.EqualFold(k, key) {
			return k, true
		}
	}
	return "", false
}
