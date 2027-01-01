package theme

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type iniKV struct {
	key string
	val string
}

type iniSection struct {
	name string
	keys []iniKV
}

type iniDocSection struct {
	name  string
	lines []string
}

func (e targetEnv) mergeINIFile(path, fallbackContent string, updates []iniSection) error {
	return e.guard.Carry(path, func() error { return mergeINIFile(path, fallbackContent, updates) })
}

func mergeINIFile(path, fallbackContent string, updates []iniSection) error {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return writeFileAtomic(path, []byte(fallbackContent))
		}
		return fmt.Errorf("read ini %s: %w", path, err)
	}
	merged := mergeINI(string(raw), updates)
	return writeFileAtomic(path, []byte(merged))
}

func mergeINI(existing string, updates []iniSection) string {
	docs := parseINISections(existing)
	updMap := make(map[string][]iniKV, len(updates))
	for _, u := range updates {
		updMap[u.name] = u.keys
	}

	seenSections := make(map[string]bool, len(updates))
	var out []string
	for i := range docs {
		sec := docs[i]
		if sec.name != "" {
			if kvs, ok := updMap[sec.name]; ok {
				seenSections[sec.name] = true
				sec.lines = applySectionKeys(sec.lines, kvs)
			}
		}
		out = append(out, sec.lines...)
	}

	for _, u := range updates {
		if seenSections[u.name] {
			continue
		}
		if len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, "")
		}
		out = append(out, "["+u.name+"]")
		for _, kv := range u.keys {
			out = append(out, kv.key+"="+kv.val)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// joinINISections is the inverse of parseINISections.
func joinINISections(docs []iniDocSection) string {
	var out []string
	for _, doc := range docs {
		out = append(out, doc.lines...)
	}
	return strings.Join(out, "\n") + "\n"
}

func parseINISections(raw string) []iniDocSection {
	if raw == "" {
		return nil
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	lines := strings.Split(normalized, "\n")

	var docs []iniDocSection
	cur := iniDocSection{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) >= 2 && strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			if len(cur.lines) > 0 || cur.name != "" {
				docs = append(docs, cur)
			}
			cur = iniDocSection{
				name:  strings.TrimSpace(trimmed[1 : len(trimmed)-1]),
				lines: []string{line},
			}
			continue
		}
		cur.lines = append(cur.lines, line)
	}
	if len(cur.lines) > 0 || cur.name != "" {
		docs = append(docs, cur)
	}
	return docs
}

func applySectionKeys(lines []string, updates []iniKV) []string {
	updMap := make(map[string]string, len(updates))
	for _, kv := range updates {
		updMap[kv.key] = kv.val
	}

	seen := make(map[string]bool, len(updates))
	out := make([]string, 0, len(lines)+len(updates))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if key, _, ok := parseINILine(trimmed); ok {
			if val, exists := updMap[key]; exists {
				if !seen[key] {
					out = append(out, key+"="+val)
					seen[key] = true
				}
				continue
			}
		}
		out = append(out, line)
	}

	trailingBlanks := countTrailingEmpty(out)
	head := append([]string{}, out[:len(out)-trailingBlanks]...)
	tail := out[len(out)-trailingBlanks:]
	for _, kv := range updates {
		if !seen[kv.key] {
			head = append(head, kv.key+"="+kv.val)
		}
	}
	return append(head, tail...)
}

func parseINILine(trimmed string) (string, string, bool) {
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "[") {
		return "", "", false
	}
	key, val, ok := strings.Cut(trimmed, "=")
	if !ok {
		return "", "", false
	}
	return strings.TrimSpace(key), strings.TrimSpace(val), true
}

func countTrailingEmpty(lines []string) int {
	n := 0
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			break
		}
		n++
	}
	return n
}
