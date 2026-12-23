package theme

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/renameio/v2"
)

// ErrLoginOff reports that the login screen is not set up for this user.
var ErrLoginOff = errors.New("the login screen is off")

// loginTarget feeds the SDDM theme. The greeter runs as another user, so it
// gets a copy of the wallpaper and files everyone may read.
type loginTarget struct{}

func (loginTarget) Name() string { return "login" }

func (loginTarget) Available(env targetEnv) bool {
	return env.deps.LoginDir != nil && env.deps.LoginDir() != ""
}

func (loginTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	dir := env.deps.LoginDir()
	data := newTemplateData(t, env)
	if data.Wallpaper != "" {
		raw, err := os.ReadFile(data.Wallpaper)
		if err != nil {
			return fmt.Errorf("read wallpaper: %w", err)
		}
		data.Wallpaper = filepath.Join(dir, "background")
		if err := writeForGreeter(data.Wallpaper, raw); err != nil {
			return err
		}
	}
	conf, err := renderTemplate(env, "sddm-login.conf.tmpl", data)
	if err != nil {
		return err
	}
	return writeForGreeter(filepath.Join(dir, "theme.conf"), []byte(conf))
}

// writeForGreeter ignores the umask: with 077 the greeter could not read the file.
func writeForGreeter(path string, data []byte) error {
	if err := renameio.WriteFile(path, data, 0o644, renameio.WithStaticPermissions(0o644)); err != nil {
		return fmt.Errorf("write login theme: %w", err)
	}
	return nil
}

// ApplyLogin writes the active theme for the login screen.
func (s *Service) ApplyLogin(ctx context.Context) error {
	id, err := s.CurrentID()
	if err != nil {
		return err
	}
	resolved, err := s.Load(id)
	if err != nil {
		return err
	}
	env := s.buildTargetEnv(resolved, s.LoadState())
	if !(loginTarget{}).Available(env) {
		return ErrLoginOff
	}
	return loginTarget{}.Apply(ctx, resolved, env)
}
