package diag

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ValidateStep records one static validation step.
type ValidateStep struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ValidateReport aggregates all `kaiki diag validate` steps.
type ValidateReport struct {
	OK    bool           `json:"ok"`
	Steps []ValidateStep `json:"steps"`
}

// Validate checks theme schemas, JSON/JSONC configs, and Hyprland config errors.
func (s *Service) Validate(ctx context.Context) ValidateReport {
	rep := ValidateReport{OK: true, Steps: []ValidateStep{}}
	add := func(st ValidateStep) {
		if !st.OK {
			rep.OK = false
		}
		rep.Steps = append(rep.Steps, st)
	}

	if s.themes != nil {
		add(s.validateThemesStep())
	}
	if s.configDir != "" {
		for _, cfg := range jsonConfigChecks() {
			full := filepath.Join(s.configDir, cfg.relPath)
			if _, err := os.Stat(full); os.IsNotExist(err) {
				continue
			}
			add(checkJSONCFile(cfg.label, full))
		}
	}
	if s.hypr != nil {
		add(s.validateHyprErrorsStep(ctx))
	}
	return rep
}

type jsonConfigSpec struct {
	label   string
	relPath string
}

func jsonConfigChecks() []jsonConfigSpec {
	return []jsonConfigSpec{
		{label: "waybar config.jsonc", relPath: filepath.Join("waybar", "config.jsonc")},
		{label: "swaync config.json", relPath: filepath.Join("swaync", "config.json")},
		{label: "fastfetch config.jsonc", relPath: filepath.Join("fastfetch", "config.jsonc")},
	}
}

func (s *Service) validateThemesStep() ValidateStep {
	checks, err := s.themes.ValidateAll()
	if err != nil {
		return ValidateStep{Name: "themes", OK: false, Detail: err.Error()}
	}
	var bad []string
	for _, c := range checks {
		if !c.Valid {
			bad = append(bad, fmt.Sprintf("%s: %s", c.ID, strings.Join(c.Errors, ", ")))
		}
	}
	if len(bad) > 0 {
		return ValidateStep{Name: "themes", OK: false, Detail: strings.Join(bad, " | ")}
	}
	return ValidateStep{Name: "themes", OK: true, Detail: fmt.Sprintf("%d theme(s)", len(checks))}
}

func (s *Service) validateHyprErrorsStep(ctx context.Context) ValidateStep {
	errs, err := s.hypr.ConfigErrors(ctx)
	if err != nil {
		return ValidateStep{Name: "hyprland configerrors", OK: false, Detail: err.Error()}
	}
	if len(errs) > 0 {
		return ValidateStep{Name: "hyprland configerrors", OK: false, Detail: strings.Join(errs, "; ")}
	}
	return ValidateStep{Name: "hyprland configerrors", OK: true, Detail: "0 errors"}
}

func checkJSONCFile(label, path string) ValidateStep {
	if err := CheckJSONFile(path); err != nil {
		return ValidateStep{Name: label, OK: false, Detail: err.Error()}
	}
	return ValidateStep{Name: label, OK: true}
}

// CheckJSONFile reports why path does not parse as JSON; comments and
// trailing commas are allowed, as Waybar and fastfetch allow them. It is the
// check `kaiki diag validate` runs, shared with `kaiki config files`.
func CheckJSONFile(path string) error {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	var dst any
	return json.Unmarshal(stripTrailingCommas(stripJSONCComments(raw)), &dst)
}

// stripJSONCComments removes // and /* */ comments outside JSON string literals.
func stripJSONCComments(src []byte) []byte {
	out := make([]byte, 0, len(src))
	inStr, escaped := false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			out = append(out, c)
			escaped, inStr = advanceJSONString(c, escaped)
			continue
		}
		if c == '"' {
			inStr = true
			out = append(out, c)
			continue
		}
		if next, ok := skipCommentAt(src, i); ok {
			i = next
			continue
		}
		out = append(out, c)
	}
	return out
}

func advanceJSONString(c byte, escaped bool) (nextEscaped, stillInStr bool) {
	if escaped {
		return false, true
	}
	if c == '\\' {
		return true, true
	}
	return false, c != '"'
}

func skipCommentAt(src []byte, i int) (int, bool) {
	if src[i] != '/' || i+1 >= len(src) {
		return i, false
	}
	if src[i+1] == '/' {
		return skipLineComment(src, i+2), true
	}
	if src[i+1] == '*' {
		return skipBlockComment(src, i+2), true
	}
	return i, false
}

func skipLineComment(src []byte, start int) int {
	j := start
	for j < len(src) && src[j] != '\n' {
		j++
	}
	return j - 1
}

func skipBlockComment(src []byte, start int) int {
	for j := start; j+1 < len(src); j++ {
		if src[j] == '*' && src[j+1] == '/' {
			return j + 1
		}
	}
	return len(src) - 1
}

// stripTrailingCommas removes trailing commas before } and ] outside JSON string literals.
func stripTrailingCommas(src []byte) []byte {
	out := make([]byte, 0, len(src))
	inStr, escaped := false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inStr {
			out = append(out, c)
			escaped, inStr = advanceJSONString(c, escaped)
			continue
		}
		if c == '"' {
			inStr = true
			out = append(out, c)
			continue
		}
		if c == ',' && nextNonSpaceIsClose(src, i+1) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func nextNonSpaceIsClose(src []byte, start int) bool {
	for j := start; j < len(src); j++ {
		switch src[j] {
		case ' ', '\t', '\r', '\n':
			continue
		case '}', ']':
			return true
		default:
			return false
		}
	}
	return false
}
