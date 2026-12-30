package anim_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func gazeService(t *testing.T) (*anim.Service, string) {
	t.Helper()
	dir := t.TempDir()
	svc := anim.New(anim.Deps{
		ConfigDir: filepath.Join(dir, "config"), CacheDir: filepath.Join(dir, "cache"), DataDir: filepath.Join(dir, "data"),
		Hypr: &fakeHypr{version: hypripc.VersionInfo{Tag: "v0.57.2", Commit: "abc1234567890"}},
	})
	seedValidHyprimate(t, svc, []byte("so"))
	cfg := anim.DefaultConfig()
	cfg.WindowStyle = anim.StyleGaze
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	return svc, filepath.Join(dir, "data", "effects", "gaze")
}

func appliedLua(t *testing.T, svc *anim.Service) string {
	t.Helper()
	if _, err := svc.Apply(context.Background(), anim.ApplyOptions{Quiet: true}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Clean(svc.OutputLuaPath()))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestApplyGazeInstallsItsEffectsAndPointsHyprimateAtThem(t *testing.T) {
	svc, dir := gazeService(t)
	lua := appliedLua(t, svc)
	for _, event := range []string{"open", "close", "move", "resize"} {
		manifest := filepath.Join(dir, event+".json")
		if !strings.Contains(lua, `effect = "`+manifest+`"`) {
			t.Errorf("animations.lua does not name the %s effect", event)
		}
	}
	// hyprimate has no style of this name: it needs one of its own under the effects.
	if !strings.Contains(lua, `style = "swarm"`) || strings.Contains(lua, `style = "gaze"`) {
		t.Error("gaze must stand on a style hyprimate knows")
	}
	// Whatever the manifests need has to be there, byte for byte.
	shipped, err := os.ReadDir("gaze")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range shipped {
		if f.IsDir() {
			continue // src, the C sources
		}
		want, err := os.ReadFile(filepath.Clean(filepath.Join("gaze", f.Name())))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Clean(filepath.Join(dir, f.Name())))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is not installed as shipped: %v", f.Name(), err)
		}
	}
}

func TestApplyGazeRestoresAnEditedEffect(t *testing.T) {
	svc, dir := gazeService(t)
	appliedLua(t, svc)
	path := filepath.Join(dir, "eye.frag")
	if err := os.WriteFile(path, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	appliedLua(t, svc)
	if raw, _ := os.ReadFile(filepath.Clean(path)); string(raw) == "broken" {
		t.Error("an outdated effect file must be replaced")
	}
}

// hyprimate shows no animation at all for a package it cannot read, so a failed install must not leave its paths.
func TestApplyGazeFallsBackToSwarmWhenTheEffectsCannotBeInstalled(t *testing.T) {
	svc, dir := gazeService(t)
	if err := os.WriteFile(filepath.Dir(dir), []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := svc.Apply(context.Background(), anim.ApplyOptions{Quiet: true})
	if err != nil || rep.Resolution.GazeError == "" {
		t.Fatalf("want a reported, not a returned failure: %v, %+v", err, rep.Resolution)
	}
	lua := appliedLua(t, svc)
	if !strings.Contains(lua, `style = "swarm"`) || strings.Contains(lua, "effect = ") {
		t.Error("want plain swarm without effect paths")
	}
}

func TestApplyGazeDryRunInstallsNothing(t *testing.T) {
	svc, dir := gazeService(t)
	if _, err := svc.Apply(context.Background(), anim.ApplyOptions{DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("dry run touched %s: %v", dir, err)
	}
}

func TestRenderGivesEffectsToGazeOnly(t *testing.T) {
	cfg := anim.DefaultConfig()
	res := anim.Resolution{EffectiveEngine: anim.EngineHyprimate, SOPath: "/x.so", GazeDir: "/fx"}
	if lua := anim.RenderAnimationsLua(cfg, res); strings.Contains(lua, "effect = ") {
		t.Error("cloth must not carry the effects of gaze")
	}
}

func TestRenderGazeFollowsTheSpeed(t *testing.T) {
	cfg := anim.DefaultConfig()
	cfg.WindowStyle, cfg.Intensity, cfg.Speed = anim.StyleGaze, anim.IntensityFull, anim.SpeedFast
	res := anim.Resolution{EffectiveEngine: anim.EngineHyprimate, SOPath: "/x.so", GazeDir: "/fx"}
	lua := anim.RenderAnimationsLua(cfg, res)
	if !strings.Contains(lua, `open = { effect = "/fx/open.json", effect_duration = 720 }`) ||
		!strings.Contains(lua, `close = { effect = "/fx/close.json", effect_duration = 576 }`) {
		t.Errorf("open and close must follow the speed:\n%s", lua)
	}
}

// A manifest that names a missing file is rejected by hyprimate only at run time.
func TestGazeManifestsNameOnlyShippedFiles(t *testing.T) {
	for _, event := range []string{"open", "close", "move", "resize"} {
		raw, err := os.ReadFile(filepath.Clean(filepath.Join("gaze", event+".json")))
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Events  []string `json:"events"`
			Helpers []string `json:"helpers"`
			Wasm    struct {
				Path string `json:"path"`
			} `json:"wasm"`
			Passes []struct {
				Vertex   string `json:"vertex"`
				Fragment string `json:"fragment"`
			} `json:"passes"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s: %v", event, err)
		}
		if len(m.Events) != 1 || m.Events[0] != event {
			t.Errorf("%s.json is for %v", event, m.Events)
		}
		files := append([]string{m.Wasm.Path}, m.Helpers...)
		for _, p := range m.Passes {
			files = append(files, p.Vertex, p.Fragment)
		}
		for _, f := range files {
			if f == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join("gaze", f)); err != nil {
				t.Errorf("%s.json: %v", event, err)
			}
		}
	}
}

// The guests are committed compiled, so that no install needs a C toolchain. This catches an
// edited source without `make effects`.
func TestGazeGuestsAreBuiltFromTheirSources(t *testing.T) {
	src := filepath.Join("gaze", "src")
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(src, "sources.sha256")))
	if err != nil {
		t.Fatal(err)
	}
	sums := map[string]string{}
	for line := range strings.Lines(string(raw)) {
		if f := strings.Fields(line); len(f) == 2 {
			sums[f[1]] = f[0]
		}
	}
	for _, name := range []string{"kit.h", "open.c", "close.c", "move.c", "resize.c"} {
		code, err := os.ReadFile(filepath.Clean(filepath.Join(src, name)))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(code)
		if sums[name] != hex.EncodeToString(sum[:]) {
			t.Errorf("%s changed: run `make effects`", name)
		}
	}
}
