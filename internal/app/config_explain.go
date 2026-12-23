package app

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// explainDomain is one status RPC whose reply carries `sources`. Adding a
// settings file to `kaiki config explain` is one entry in explainDomains.
type explainDomain struct {
	// name prefixes every field: "anim" gives "anim.speed".
	name string
	// method is the status RPC asked when kaikid runs.
	method string
	// values is the key of the reply's object that holds the fields named by
	// `sources`; empty when they sit at the top of the reply.
	values string
	// local builds the same reply without kaikid.
	local func(context.Context) (any, error)
}

func explainDomains() []explainDomain {
	return []explainDomain{
		{name: "anim", method: protocol.MethodAnimStatus, values: "config", local: func(ctx context.Context) (any, error) {
			return animStatusWithSources(ctx, buildAnimService(), buildThemeService())
		}},
		{name: "overlay", method: protocol.MethodOverlayStatus, local: func(context.Context) (any, error) {
			themes, mgr := buildThemeService(), buildOverlayManager()
			// kaikid's manager learns the theme's clock look at start; a
			// fresh one has to be told, or a missing overlay.json would
			// read as the built-in look.
			if resolved, _, ok := activeThemeStyle(themes); ok {
				applyThemeClockDefaults(mgr, resolved)
			}
			return overlayStatusWithSources(mgr, themes)
		}},
		{name: "fonts", method: protocol.MethodThemeFontsList, values: "active", local: func(ctx context.Context) (any, error) {
			return buildThemeService().ListFonts(ctx)
		}},
		{name: "ui", method: protocol.MethodThemeUIStatus, values: "values", local: func(context.Context) (any, error) {
			return buildThemeService().UIStatus("")
		}},
		{name: "desktop", method: protocol.MethodDesktopStatus, values: "values", local: func(context.Context) (any, error) {
			return buildDesktopService().Status(), nil
		}},
		{name: "sound", method: protocol.MethodSoundStatus, local: func(context.Context) (any, error) {
			// A broken value keeps its default and the rest still applies,
			// as in kaikid; `kaiki sound status` is where the error shows.
			settings, _ := loadSoundSettings()
			return soundResolver().Describe(settings), nil
		}},
		{name: "notify", method: protocol.MethodNotifySettings, local: func(ctx context.Context) (any, error) {
			return applyNotifySettings(ctx, notify.SettingsPatch{}, false)
		}},
	}
}

func explainDomainNames() string {
	var names []string
	for _, d := range explainDomains() {
		names = append(names, d.name)
	}
	return strings.Join(names, ", ")
}

// explainRow is one line of `kaiki config explain`.
type explainRow struct {
	Field string `json:"field"`
	Value any    `json:"value"`
	origin.Source
}

func runConfigExplain(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("explain", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil || fs.NArg() > 1 {
		_, _ = fmt.Fprintln(stderr, configUsage)
		return 2
	}
	domains, field, ok := selectExplainDomains(fs.Arg(0))
	if !ok {
		_, _ = fmt.Fprintf(stderr, "kaiki config explain: unknown domain in %q; the domains are %s\n", fs.Arg(0), explainDomainNames())
		return 2
	}
	rows, code := collectExplainRows(ctx, domains, stderr)
	if field != "" {
		all := rows
		rows = slices.DeleteFunc(slices.Clone(all), func(r explainRow) bool {
			return r.Field != field && !strings.HasPrefix(r.Field, field+".")
		})
		if len(rows) == 0 && code == 0 {
			_, _ = fmt.Fprintf(stderr, "kaiki config explain: no field %q; %s has: %s\n", field, domains[0].name, fieldNames(all))
			return 1
		}
	}
	if out := writeOutput(stdout, stderr, *asJSON, rows, func(w io.Writer) { formatExplain(w, rows) }); out != 0 {
		return out
	}
	return code
}

// collectExplainRows gathers the rows of every domain. One broken file must
// not hide the other domains: its error is printed, the exit status is 1,
// and the rest is still explained.
func collectExplainRows(ctx context.Context, domains []explainDomain, stderr io.Writer) ([]explainRow, int) {
	rows := []explainRow{}
	code := 0
	for _, d := range domains {
		domainRows, err := d.rows(ctx)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "kaiki config explain: %s: %v\n", d.name, err)
			code = 1
			continue
		}
		rows = append(rows, domainRows...)
	}
	return rows, code
}

// selectExplainDomains reads "domain" or "domain.field". field is the whole
// argument when it names more than a domain, and empty otherwise.
func selectExplainDomains(arg string) (domains []explainDomain, field string, ok bool) {
	if arg == "" {
		return explainDomains(), "", true
	}
	name, _, hasField := strings.Cut(arg, ".")
	for _, d := range explainDomains() {
		if d.name != name {
			continue
		}
		if hasField {
			field = arg
		}
		return []explainDomain{d}, field, true
	}
	return nil, "", false
}

func fieldNames(rows []explainRow) string {
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Field
	}
	return strings.Join(names, ", ")
}

// rows asks kaikid for the status, or builds it here when kaikid is not
// running or is too old to send sources, and flattens it to rows.
func (d explainDomain) rows(ctx context.Context) ([]explainRow, error) {
	var reply json.RawMessage
	used, err := tryDaemonCall(ctx, d.method, nil, &reply)
	if used && err == nil {
		if rows := d.flatten(reply); len(rows) > 0 {
			return rows, nil
		}
	}
	// A daemon that answered with an error (a broken file) is asked no
	// further: the local read reports the same file, in the same words.
	status, err := d.local(ctx)
	if err != nil {
		return nil, err
	}
	reply, err = json.Marshal(status)
	if err != nil {
		return nil, err
	}
	return d.flatten(reply), nil
}

func (d explainDomain) flatten(reply json.RawMessage) []explainRow {
	var doc map[string]any
	if err := json.Unmarshal(reply, &doc); err != nil {
		return nil
	}
	var head struct {
		Sources origin.Sources `json:"sources"`
	}
	if err := json.Unmarshal(reply, &head); err != nil {
		return nil
	}
	var values any = doc
	if d.values != "" {
		values = doc[d.values]
	}
	rows := make([]explainRow, 0, len(head.Sources))
	for key, src := range head.Sources {
		rows = append(rows, explainRow{Field: d.name + "." + key, Value: lookupField(values, key), Source: src})
	}
	slices.SortFunc(rows, func(a, b explainRow) int { return strings.Compare(a.Field, b.Field) })
	return rows
}

// lookupField walks a dotted field name through a decoded reply. A list is
// entered by the "id" of its items, which is how a status lists its events.
func lookupField(v any, key string) any {
	for _, part := range strings.Split(key, ".") {
		switch node := v.(type) {
		case map[string]any:
			v = node[part]
		case []any:
			v = nil
			for _, item := range node {
				if obj, ok := item.(map[string]any); ok && obj["id"] == part {
					v = obj
					break
				}
			}
		default:
			return nil
		}
	}
	return v
}

func formatExplain(w io.Writer, rows []explainRow) {
	home, _ := os.UserHomeDir()
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.Field, formatExplainValue(r.Value), r.Layer, describeSourceFile(r.Source, home))
	}
	_ = tw.Flush()
}

func formatExplainValue(v any) string {
	switch val := v.(type) {
	case nil:
		return "-"
	case string:
		if val == "" {
			return `""`
		}
		return val
	default:
		raw, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprint(val)
		}
		return string(raw)
	}
}

// describeSourceFile is the "file" column: what to open to change the value.
func describeSourceFile(src origin.Source, home string) string {
	file := shortenHome(src.File, home)
	switch src.Layer {
	case origin.Theme:
		switch {
		case file == "":
			return "built-in theme " + src.Theme
		case src.ShadowsBuiltin:
			return file + " (replaces the built-in theme " + src.Theme + ")"
		}
	case origin.UserTheme:
		return file + " (themes." + src.Theme + ")"
	}
	if file == "" {
		return "-"
	}
	return file
}

func shortenHome(path, home string) string {
	if rest, ok := strings.CutPrefix(path, home+"/"); ok && home != "" {
		return "~/" + rest
	}
	return path
}
