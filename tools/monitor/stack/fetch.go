package stack

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

var errDownload = errors.New("download failed")

// fetchPackage unpacks a signed Arch package into the cache and returns the
// directory. Nothing is installed.
func (s *Stack) fetchPackage(ctx context.Context, name, version string) (string, error) {
	dest := filepath.Join(s.Cache, name+"-"+version)
	if _, err := os.Stat(dest); err == nil {
		return dest, nil
	}
	_, _ = fmt.Fprintf(s.Log, "monitor: downloading %s %s\n", name, version)
	pkg := dest + "-x86_64.pkg.tar.zst"
	part := dest + ".part"
	defer func() { _ = errors.Join(os.Remove(pkg), os.Remove(pkg+".sig"), os.RemoveAll(part)) }()
	for _, file := range []string{pkg, pkg + ".sig"} {
		// The archive keeps every version; a mirror only the newest.
		url := fmt.Sprintf("https://archive.archlinux.org/packages/%s/%s/%s", name[:1], name, filepath.Base(file))
		if err := download(ctx, url, file); err != nil {
			return "", err
		}
	}
	if err := run(command(ctx, "pacman-key", "--verify", pkg+".sig", pkg)); err != nil {
		return "", err
	}
	if err := errors.Join(os.RemoveAll(part), os.MkdirAll(part, 0o700)); err != nil {
		return "", err
	}
	if err := run(command(ctx, "bsdtar", "-xf", pkg, "-C", part)); err != nil {
		return "", err
	}
	return dest, os.Rename(part, dest)
}

func download(ctx context.Context, url, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s: %s", errDownload, url, resp.Status)
	}
	f, err := os.Create(path) //nolint:gosec // G304: a file in the tool's own cache
	if err != nil {
		return err
	}
	_, err = io.Copy(f, resp.Body)
	return errors.Join(err, f.Close())
}

// fetchPlugin installs a Grafana plugin of one version into dir.
func (s *Stack) fetchPlugin(ctx context.Context, grafana, home, dir, id, version string) error {
	dest := filepath.Join(dir, id+"-"+version)
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	_, _ = fmt.Fprintf(s.Log, "monitor: downloading Grafana's plugin %s %s\n", id, version)
	part := filepath.Join(s.Cache, "plugin.part")
	defer func() { _ = os.RemoveAll(part) }()
	// Another version left by an older checkout would be loaded as well.
	old, err := filepath.Glob(filepath.Join(dir, id+"-[0-9]*"))
	if err != nil {
		return err
	}
	for _, path := range append(old, part) {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := run(command(ctx, grafana, "cli", "--homepath", home, "--pluginsDir", part, "plugins", "install", id, version)); err != nil {
		return err
	}
	return os.Rename(filepath.Join(part, id), dest)
}
