package theme

import (
	"context"
	"path/filepath"
)

type readersTarget struct{}

func (readersTarget) Name() string { return "readers" }
func (readersTarget) Available(env targetEnv) bool {
	return env.deps.ConfigDir != "" && (env.hasBin("zathura") || env.hasBin("swayimg") || env.hasBin("mpv"))
}

func (readersTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	data := newTemplateData(t, env)
	targets := []struct {
		bin     string
		tpl     string
		outPath string
	}{
		{"zathura", "zathurarc.tmpl", filepath.Join(env.deps.ConfigDir, "zathura", "zathurarc")},
		{"swayimg", "swayimg.lua.tmpl", filepath.Join(env.deps.ConfigDir, "swayimg", "init.lua")},
		{"mpv", "mpv.conf.tmpl", filepath.Join(env.deps.ConfigDir, "mpv", "mpv.conf")},
		{"mpv", "uosc.conf.tmpl", filepath.Join(env.deps.ConfigDir, "mpv", "script-opts", "uosc.conf")},
	}
	for _, item := range targets {
		if !env.hasBin(item.bin) {
			continue
		}
		if err := renderAndWrite(env, item.tpl, item.outPath, data); err != nil {
			return err
		}
	}
	return nil
}
