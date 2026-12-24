package stack

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// BuildKaikid returns the Build of a checkout: kaikid with the monitor tag.
func BuildKaikid(repo, cache string) func(context.Context) error {
	return func(ctx context.Context) error {
		version, err := command(ctx, filepath.Join(repo, "scripts", "version.sh")).Output()
		if err != nil {
			return fmt.Errorf("version of the checkout: %w", err)
		}
		built := filepath.Join(cache, "kaikid.new")
		cmd := command(ctx, "go", "build", "-p=2", "-tags=monitor", "-o", built,
			"-ldflags=-X github.com/LapisuZXC/KaikiDE/internal/app.Version="+strings.TrimSpace(string(version))+".monitor", "./cmd/kaikid")
		cmd.Dir = repo
		// /tmp is often memory, which is what a measurement must not eat.
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTMPDIR="+cache)
		if err := run(cmd); err != nil {
			return err
		}
		return os.Rename(built, filepath.Join(cache, "kaikid")) // a running program cannot be written over
	}
}

// CheckNotOlder returns the CheckLive of a checkout: it must have every commit
// of the running kaikid, or the desktop would lose features while monitored.
func CheckNotOlder(repo string) func(context.Context, string) error {
	return func(ctx context.Context, running string) error {
		out, err := command(ctx, running, "version").Output()
		if err != nil {
			return fmt.Errorf("version of the running kaikid: %w", err)
		}
		version := strings.TrimSpace(strings.TrimPrefix(string(out), "kaikid"))
		cmd := command(ctx, "git", "merge-base", "--is-ancestor", revision(version), "HEAD")
		cmd.Dir = repo
		if cmd.Run() != nil {
			return fmt.Errorf("%w: this checkout lacks commits of the running kaikid %s, or does not know it; update it first", errRefused, version)
		}
		return nil
	}
}

// revision is the commit or tag scripts/version.sh made a version from.
func revision(version string) string {
	if m := regexp.MustCompile(`\.g([0-9a-f]{7,})`).FindStringSubmatch(version); m != nil {
		return m[1]
	}
	return "v" + strings.TrimSuffix(version, ".dirty")
}
