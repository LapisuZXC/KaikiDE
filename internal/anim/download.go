package anim

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxToolchainBytes int64 = 512 << 20
	maxRedirects            = 5
)

func isAllowedBuildHost(host string) bool {
	switch strings.ToLower(host) {
	case "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return true
	default:
		return false
	}
}

// DownloadToolchain downloads a file over an HTTPS allowlist, validating every redirect and optional SHA-256.
func (s *Service) DownloadToolchain(ctx context.Context, rawURL, dstPath, expectedSHA256 string) (string, error) {
	resp, err := s.fetchWithAllowlistedRedirects(ctx, rawURL)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o750); err != nil {
		return "", fmt.Errorf("%w: mkdir downloads: %w", ErrBuildFailed, err)
	}
	return streamToFileAndHash(resp.Body, dstPath, expectedSHA256)
}

func (s *Service) fetchWithAllowlistedRedirects(ctx context.Context, startURL string) (*http.Response, error) {
	client := s.noAutoRedirectClient()
	curURL := startURL

	for hop := 0; hop <= maxRedirects; hop++ {
		if err := validateDownloadURL(curURL); err != nil {
			return nil, err
		}
		resp, err := doSingleGET(ctx, client, curURL)
		if err != nil {
			return nil, err
		}
		if isRedirectStatus(resp.StatusCode) {
			nextURL, rErr := resolveRedirectLocation(curURL, resp.Header.Get("Location"))
			_ = resp.Body.Close()
			if rErr != nil {
				return nil, rErr
			}
			curURL = nextURL
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("%w: download %s returned HTTP %d", ErrBuildFailed, curURL, resp.StatusCode)
		}
		return resp, nil
	}
	return nil, fmt.Errorf("%w: too many redirects from %s", ErrUnsafeURL, startURL)
}

func doSingleGET(ctx context.Context, client HTTPClient, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %w", ErrBuildFailed, err)
	}
	req.Header.Set("User-Agent", "KaikiDE/0.1 (clean-arch-builder)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: download %s: %w", ErrBuildFailed, rawURL, err)
	}
	if resp.Request != nil && resp.Request.URL != nil {
		if err := validateDownloadURL(resp.Request.URL.String()); err != nil {
			_ = resp.Body.Close()
			return nil, err
		}
	}
	return resp, nil
}

func (s *Service) noAutoRedirectClient() HTTPClient {
	stopRedirect := func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if s.deps.HTTP == nil {
		return &http.Client{Timeout: 10 * time.Minute, CheckRedirect: stopRedirect}
	}
	if hc, ok := s.deps.HTTP.(*http.Client); ok {
		cloned := *hc
		cloned.CheckRedirect = stopRedirect
		return &cloned
	}
	return s.deps.HTTP
}

func isRedirectStatus(code int) bool {
	return code == http.StatusMovedPermanently ||
		code == http.StatusFound ||
		code == http.StatusSeeOther ||
		code == http.StatusTemporaryRedirect ||
		code == http.StatusPermanentRedirect
}

func resolveRedirectLocation(baseRaw, loc string) (string, error) {
	if strings.TrimSpace(loc) == "" {
		return "", fmt.Errorf("%w: redirect missing Location header", ErrUnsafeURL)
	}
	base, err := url.Parse(baseRaw)
	if err != nil {
		return "", fmt.Errorf("%w: parse base url: %w", ErrUnsafeURL, err)
	}
	ref, err := url.Parse(loc)
	if err != nil {
		return "", fmt.Errorf("%w: parse redirect url %q: %w", ErrUnsafeURL, loc, err)
	}
	next := base.ResolveReference(ref).String()
	if err := validateDownloadURL(next); err != nil {
		return "", err
	}
	return next, nil
}

func validateDownloadURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || !isAllowedBuildHost(u.Hostname()) {
		return fmt.Errorf("%w: %q is not an allowlisted HTTPS toolchain host", ErrUnsafeURL, rawURL)
	}
	return nil
}

func streamToFileAndHash(body io.Reader, dstPath, expectedSHA256 string) (hashHex string, retErr error) {
	f, err := os.CreateTemp(filepath.Dir(dstPath), ".kaiki-dl-*.tmp")
	if err != nil {
		return "", fmt.Errorf("%w: create temp download file: %w", ErrBuildFailed, err)
	}
	tmpPath := f.Name()
	defer func() {
		if retErr != nil {
			_ = f.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	h := sha256.New()
	limited := io.LimitReader(body, maxToolchainBytes+1)
	n, err := io.Copy(io.MultiWriter(f, h), limited)
	if err != nil {
		return "", fmt.Errorf("%w: stream download: %w", ErrBuildFailed, err)
	}
	if n > maxToolchainBytes {
		return "", fmt.Errorf("%w: archive exceeds %d bytes limit", ErrBuildFailed, maxToolchainBytes)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("%w: close %s: %w", ErrBuildFailed, tmpPath, err)
	}
	gotHash := hex.EncodeToString(h.Sum(nil))
	if expectedSHA256 != "" && !strings.EqualFold(gotHash, expectedSHA256) {
		return "", fmt.Errorf("%w: expected %s, got %s", ErrChecksumMismatch, expectedSHA256, gotHash)
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return "", fmt.Errorf("%w: finalize %s: %w", ErrBuildFailed, dstPath, err)
	}
	return gotHash, nil
}
