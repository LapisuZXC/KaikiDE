// Package gitrepo makes shallow clones of the git repositories that carry
// content KaikiDE cannot ship itself: theme repositories (`kaiki theme import
// <url>`) and add-on packs (`kaiki pack apply <url>`). It runs the git binary,
// so the binaries stay CGO-free.
package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrClone wraps a failed clone.
var ErrClone = errors.New("clone git repository")

// IsURL reports whether src is a repository URL rather than a local path. Only
// URL forms git itself fetches are taken, so a local path is never mistaken
// for one. Plain http:// is left out: a pack or theme writes into ~/.config,
// so it is not fetched over a channel anyone on the path can rewrite.
func IsURL(src string) bool {
	for _, prefix := range []string{"https://", "ssh://", "git@", "file://"} {
		if strings.HasPrefix(src, prefix) {
			return true
		}
	}
	return false
}

// RepoName is the last path element of url without ".git", or "repo" when
// the URL has none usable as a directory name.
func RepoName(url string) string {
	trimmed := strings.TrimRight(url, "/")
	if i := strings.LastIndexAny(trimmed, "/:"); i >= 0 {
		trimmed = trimmed[i+1:]
	}
	name := strings.TrimSuffix(trimmed, ".git")
	if name == "" || name == "." || name == ".." {
		return "repo"
	}
	return name
}

// WithoutCredentials drops the user part of an http(s) URL, where people put
// access tokens, so that it can be printed and kept. An ssh URL keeps its user,
// which is needed and no secret, unless a password comes with it.
func WithoutCredentials(src string) string {
	scheme, rest, ok := strings.Cut(src, "://")
	if !ok {
		return src
	}
	// By hand: net/url refuses a URL whose password it cannot decode, and that
	// one is a secret too.
	host, path, hasPath := strings.Cut(rest, "/")
	at := strings.LastIndex(host, "@")
	if at < 0 || (scheme != "https" && scheme != "http" && !strings.Contains(host[:at], ":")) {
		return src
	}
	shown := scheme + "://" + host[at+1:]
	if hasPath {
		shown += "/" + path
	}
	return shown
}

// Clone makes a shallow clone of url in a new temporary directory, named
// after the repository, and returns it with a cleanup that removes it.
// Prompts are off, so a private repository without credentials fails instead
// of hanging; submodules are not fetched.
func Clone(ctx context.Context, url string) (string, func(), error) {
	tmp, err := os.MkdirTemp("", "kaiki-git-*")
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrClone, err)
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	dir := filepath.Join(tmp, RepoName(url))
	//nolint:gosec // G204: fixed git binary, no shell; "--" keeps the URL from being read as an option.
	cmd := exec.CommandContext(ctx, "git", "clone", "--quiet", "--depth=1", "--", url, dir)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		shown := WithoutCredentials(url)
		detail := strings.ReplaceAll(strings.TrimSpace(string(out)), url, shown)
		return "", nil, fmt.Errorf("%w %s: %w: %s", ErrClone, shown, err, detail)
	}
	return dir, cleanup, nil
}
