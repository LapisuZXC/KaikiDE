package layout_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/layout"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestResolve(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  map[string]string
		home string
		want layout.Dirs
	}{
		{
			name: "defaults under home",
			home: "/h",
			want: layout.Dirs{
				ConfigRoot: "/h/.config", Config: "/h/.config/kaiki", State: "/h/.local/state/kaiki",
				Cache: "/h/.cache/kaiki", Data: "/h/.local/share/kaiki",
			},
		},
		{
			name: "xdg variables win",
			home: "/h",
			env:  map[string]string{"XDG_CONFIG_HOME": "/c", "XDG_STATE_HOME": "/s", "XDG_CACHE_HOME": "/k", "XDG_DATA_HOME": "/d"},
			want: layout.Dirs{ConfigRoot: "/c", Config: "/c/kaiki", State: "/s/kaiki", Cache: "/k/kaiki", Data: "/d/kaiki"},
		},
		{
			name: "relative xdg values are ignored as the spec requires",
			home: "/h",
			env:  map[string]string{"XDG_STATE_HOME": "rel/state"},
			want: layout.Dirs{
				ConfigRoot: "/h/.config", Config: "/h/.config/kaiki", State: "/h/.local/state/kaiki",
				Cache: "/h/.cache/kaiki", Data: "/h/.local/share/kaiki",
			},
		},
		{
			name: "no home and no xdg leaves paths empty",
			want: layout.Dirs{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := layout.Resolve(envMap(tt.env), tt.home); got != tt.want {
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func testDirs(t *testing.T) layout.Dirs {
	t.Helper()
	return layout.Resolve(envMap(nil), t.TempDir())
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func TestMigrateCopiesLegacyFilesAndKeepsOldCopies(t *testing.T) {
	t.Parallel()
	d := testDirs(t)
	legacy := map[string]string{
		filepath.Join(d.Cache, "state.json"):    `{"theme":"kage"}`,
		filepath.Join(d.Cache, "pomodoro.json"): `{"status":"idle"}`,
		filepath.Join(d.Cache, "calendar.json"): `{"active_vault":"x"}`,
		filepath.Join(d.Cache, "overlay.json"):  `{"desktop_clock":true}`,
		filepath.Join(d.Data, "written.json"):   `{}`,
	}
	for p, body := range legacy {
		writeFile(t, p, body)
	}

	rep := layout.Migrate(d)

	want := map[string]string{
		filepath.Join(d.State, "state.json"):    `{"theme":"kage"}`,
		filepath.Join(d.State, "pomodoro.json"): `{"status":"idle"}`,
		filepath.Join(d.State, "calendar.json"): `{"active_vault":"x"}`,
		filepath.Join(d.Config, "overlay.json"): `{"desktop_clock":true}`,
		filepath.Join(d.State, "written.json"):  `{}`,
	}
	for p, body := range want {
		if got := readFile(t, p); got != body {
			t.Errorf("%s = %q, want %q", p, got, body)
		}
	}
	for p, body := range legacy {
		if got := readFile(t, p); got != body {
			t.Errorf("legacy %s changed or removed: %q", p, got)
		}
	}
	if len(rep.Copied) != 5 || len(rep.Warnings) != 0 {
		t.Errorf("report = %+v, want 5 copies and no warnings", rep)
	}
}

func TestMigrateIsIdempotentAndNeverOverwrites(t *testing.T) {
	t.Parallel()
	d := testDirs(t)
	writeFile(t, filepath.Join(d.Cache, "state.json"), `{"theme":"old"}`)
	writeFile(t, filepath.Join(d.State, "state.json"), `{"theme":"new"}`)

	first := layout.Migrate(d)
	second := layout.Migrate(d)

	if got := readFile(t, filepath.Join(d.State, "state.json")); got != `{"theme":"new"}` {
		t.Errorf("new state overwritten: %q", got)
	}
	if len(first.Copied) != 0 || len(second.Copied) != 0 {
		t.Errorf("copies = %d then %d, want 0 and 0", len(first.Copied), len(second.Copied))
	}
}

func TestMigrateConvertsYAMLToJSON(t *testing.T) {
	t.Parallel()
	d := testDirs(t)
	writeFile(t, filepath.Join(d.Config, "targets.yaml"), "targets:\n  - name: foot\n    template: foot.tmpl\n    output: ~/.config/foot/colors.ini\n    reload_cmd: [pkill, -USR1, foot]\n")
	writeFile(t, filepath.Join(d.Config, "local.yaml"), "")

	rep := layout.Migrate(d)

	var targets struct {
		Targets []struct {
			Name      string   `json:"name"`
			Template  string   `json:"template"`
			Output    string   `json:"output"`
			ReloadCmd []string `json:"reload_cmd"`
		} `json:"targets"`
	}
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(d.Config, "targets.json"))), &targets); err != nil {
		t.Fatalf("targets.json is not JSON: %v", err)
	}
	if len(targets.Targets) != 1 || targets.Targets[0].Name != "foot" || targets.Targets[0].ReloadCmd[1] != "-USR1" {
		t.Errorf("targets.json = %+v", targets)
	}
	if got := readFile(t, filepath.Join(d.Config, "local.json")); got != "{}\n" {
		t.Errorf("empty local.yaml became %q, want {}", got)
	}
	if got := readFile(t, filepath.Join(d.Config, "targets.yaml")); got == "" {
		t.Error("targets.yaml was emptied")
	}
	if len(rep.Copied) != 2 {
		t.Errorf("copies = %+v, want 2", rep.Copied)
	}
}

func TestMigrateWarnsOnBrokenYAMLAndWritesNothing(t *testing.T) {
	t.Parallel()
	d := testDirs(t)
	writeFile(t, filepath.Join(d.Config, "targets.yaml"), "targets: [broken")

	rep := layout.Migrate(d)

	if _, err := os.Stat(filepath.Join(d.Config, "targets.json")); !os.IsNotExist(err) {
		t.Errorf("targets.json written from broken YAML: %v", err)
	}
	if len(rep.Warnings) != 1 {
		t.Errorf("warnings = %v, want one", rep.Warnings)
	}
}

func TestMigrateWithEmptyDirsIsNoop(t *testing.T) {
	t.Parallel()
	if rep := layout.Migrate(layout.Dirs{}); len(rep.Copied) != 0 || len(rep.Warnings) != 0 {
		t.Errorf("report = %+v, want empty", rep)
	}
}

func TestYAMLToJSON(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "mapping", in: "a: 1\nb: [x]\n", want: "{\n  \"a\": 1,\n  \"b\": [\n    \"x\"\n  ]\n}\n"},
		{name: "empty document", in: "", want: "{}\n"},
		{name: "malformed", in: "a: [", wantErr: true},
		{name: "non-string keys", in: "1: a\n", want: "{\n  \"1\": \"a\"\n}\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := layout.YAMLToJSON([]byte(tt.in))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && string(got) != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
