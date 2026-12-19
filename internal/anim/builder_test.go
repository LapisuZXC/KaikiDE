package anim_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

var errCmdFailed = errors.New("command failed")

type fakeBuildRunner struct {
	calls         [][]string
	pkgErr        error
	createSO      bool
	installSOPath string
	hyprOut       string
}

func (r *fakeBuildRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	r.calls = append(r.calls, append([]string{name}, args...))
	switch name {
	case "pkg-config":
		return "", "", r.pkgErr
	case "tar":
		r.simulateTarExtract(args)
	case "git":
		if len(args) >= 2 && args[0] == "init" {
			_ = os.MkdirAll(filepath.Join(args[1], ".git"), 0o750)
		}
	case "cmake":
		if r.createSO && slices.Contains(args, "--build") {
			buildDir := args[1]
			_ = os.MkdirAll(buildDir, 0o750)
			_ = os.WriteFile(filepath.Join(buildDir, "hyprimate.so"), []byte("compiled-hyprimate-elf"), 0o600)
		}
		if r.installSOPath != "" && slices.Contains(args, "--install") {
			_ = os.MkdirAll(filepath.Dir(r.installSOPath), 0o750)
			_ = os.WriteFile(r.installSOPath, []byte("installed-hyprimate-elf"), 0o600)
		}
	case "Hyprland":
		return r.hyprOut, "", nil
	}
	return "", "", nil
}

func (r *fakeBuildRunner) simulateTarExtract(args []string) {
	idx := slices.Index(args, "-C")
	if idx < 0 || idx+1 >= len(args) {
		return
	}
	dst := args[idx+1]
	if strings.HasSuffix(dst, "wasi-sdk") {
		_ = os.MkdirAll(filepath.Join(dst, "bin"), 0o750)
		_ = os.WriteFile(filepath.Join(dst, "bin", "clang"), []byte("clang"), 0o600)
	}
	if strings.HasSuffix(dst, "wasmtime") {
		_ = os.MkdirAll(filepath.Join(dst, "lib"), 0o750)
		_ = os.WriteFile(filepath.Join(dst, "lib", "libwasmtime.so"), []byte("libwasmtime"), 0o600)
	}
}

type fakeHTTP struct {
	reqs   []string
	status int
	fn     func(req *http.Request) (*http.Response, error)
}

func (h *fakeHTTP) Do(req *http.Request) (*http.Response, error) {
	h.reqs = append(h.reqs, req.URL.String())
	if h.fn != nil {
		return h.fn(req)
	}
	code := h.status
	if code == 0 {
		code = http.StatusOK
	}
	return &http.Response{
		StatusCode: code,
		Body:       io.NopCloser(bytes.NewReader([]byte("tarball-stub"))),
		Header:     make(http.Header),
		Request:    req,
	}, nil
}

func TestBuildHyprimateFreshCachedAndForce(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	runner := &fakeBuildRunner{
		createSO: true,
		hyprOut:  "Hyprland 0.57.2 built from branch main at commit 11cbc6c577b84ffb (tag: v0.57.2)\nVersion ABI string: 11cbc6c577b84ffb_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6\n",
	}
	httpClient := &fakeHTTP{}
	svc := anim.New(anim.Deps{
		HomeDir:  home,
		Runner:   runner,
		HTTP:     httpClient,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Now:      func() time.Time { return time.Date(2026, 12, 10, 21, 0, 0, 0, time.UTC) },
	})

	res, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{}))
	if err != nil {
		t.Fatalf("BuildHyprimate fresh: %v", err)
	}
	assertFreshBuildResult(t, res, len(httpClient.reqs), runner.calls)

	verifySvc := anim.New(anim.Deps{
		HomeDir: home,
		Hypr: &fakeHypr{version: hypripc.VersionInfo{
			Tag:     "v0.57.2",
			Commit:  "11cbc6c577b84ffb",
			ABIHash: "11cbc6c577b84ffb_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6",
		}},
	})
	if r := verifySvc.ResolveEngine(context.Background(), anim.DefaultConfig()); r.EffectiveEngine != anim.EngineHyprimate || r.Fallback {
		t.Fatalf("ResolveEngine after build = %+v, want hyprimate", r)
	}
	if res.RestartRequired {
		t.Errorf("res.RestartRequired = true, want false when running ABI matches installed")
	}

	// Simulate post-pacman -Syu build where running Hyprland has older hg_0.7 ABI than installed Hyprland (hg_0.8).
	outdatedSessionSvc := anim.New(anim.Deps{
		HomeDir:  t.TempDir(),
		Runner:   runner,
		HTTP:     &fakeHTTP{},
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Hypr: &fakeHypr{version: hypripc.VersionInfo{
			Tag:     "v0.57.2",
			Commit:  "11cbc6c577b84ffb",
			ABIHash: "11cbc6c577b84ffb_aq_0.16_hu_0.14_hg_0.7_hc_0.1_hlg_0.6",
		}},
	})
	resMismatch, err := outdatedSessionSvc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{}))
	if err != nil {
		t.Fatalf("BuildHyprimate with outdated running session: %v", err)
	}
	if !resMismatch.RestartRequired {
		t.Errorf("RestartRequired = false, want true when running ABI differs from installed Hyprland")
	}
	if !strings.Contains(resMismatch.Stamp.ABIHash, "hg_0.8") {
		t.Errorf("Stamp.ABIHash = %q, want installed hg_0.8 hash", resMismatch.Stamp.ABIHash)
	}

	// Rebuilding without --force reuses the toolchain and skips git init.
	httpClient.reqs = nil
	runner.calls = nil
	res2, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{}))
	if err != nil {
		t.Fatalf("BuildHyprimate cached: %v", err)
	}
	if !res2.ReusedToolchain || len(httpClient.reqs) != 0 {
		t.Errorf("cached build reused=%t httpReqs=%d, want true and 0", res2.ReusedToolchain, len(httpClient.reqs))
	}

	// With Force=true the toolchain is downloaded again into a cleaned directory.
	res3, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{Force: true, RepoRef: "deadbeef1234"}))
	if err != nil {
		t.Fatalf("BuildHyprimate force: %v", err)
	}
	if res3.ReusedToolchain || len(httpClient.reqs) != 2 {
		t.Errorf("force build reused=%t httpReqs=%d, want false and 2", res3.ReusedToolchain, len(httpClient.reqs))
	}
}

func assertFreshBuildResult(t *testing.T, res anim.BuildResult, reqCount int, calls [][]string) {
	t.Helper()
	if res.ReusedToolchain || reqCount != 2 {
		t.Errorf("fresh build reused=%t httpReqs=%d, want false and 2", res.ReusedToolchain, reqCount)
	}
	if res.Stamp.HyprlandTag != "v0.57.2" || res.Stamp.HyprlandCommit != "11cbc6c577b84ffb" || res.Stamp.SOSHA256 == "" {
		t.Errorf("unexpected ABIStamp: %+v", res.Stamp)
	}
	assertCmakeConfigureAndInstall(t, calls)
}

func TestBuildHyprimateChecksDependenciesAndHTTPErrors(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	missingToolSvc := anim.New(anim.Deps{
		HomeDir: home,
		Runner:  &fakeBuildRunner{},
		LookPath: func(bin string) (string, error) {
			if bin == "cmake" {
				return "", os.ErrNotExist
			}
			return "/usr/bin/" + bin, nil
		},
	})
	if _, err := missingToolSvc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{})); !errors.Is(err, anim.ErrMissingDependency) {
		t.Errorf("missing cmake err = %v, want ErrMissingDependency", err)
	}

	missingHeadersSvc := anim.New(anim.Deps{
		HomeDir:  home,
		Runner:   &fakeBuildRunner{pkgErr: errCmdFailed},
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
	if _, err := missingHeadersSvc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{})); !errors.Is(err, anim.ErrMissingDependency) {
		t.Errorf("missing hyprland headers err = %v, want ErrMissingDependency", err)
	}

	httpErrSvc := anim.New(anim.Deps{
		HomeDir:  home,
		Runner:   &fakeBuildRunner{},
		HTTP:     &fakeHTTP{status: http.StatusNotFound},
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
	if _, err := httpErrSvc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{})); !errors.Is(err, anim.ErrBuildFailed) {
		t.Errorf("HTTP 404 err = %v, want ErrBuildFailed", err)
	}
}

func TestDownloadToolchainEnforcesAllowlistRedirectsAndChecksum(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	dst := filepath.Join(tmp, "archive.tar.gz")
	svc := anim.New(anim.Deps{HomeDir: tmp, HTTP: &fakeHTTP{}})

	if _, err := svc.DownloadToolchain(context.Background(), "http://github.com/a/b.tar.gz", dst, ""); !errors.Is(err, anim.ErrUnsafeURL) {
		t.Errorf("http scheme err = %v, want ErrUnsafeURL", err)
	}
	if _, err := svc.DownloadToolchain(context.Background(), "https://evil.example.com/a.tar.gz", dst, ""); !errors.Is(err, anim.ErrUnsafeURL) {
		t.Errorf("unlisted host err = %v, want ErrUnsafeURL", err)
	}
	if _, err := svc.DownloadToolchain(context.Background(), anim.WASISDKURL, dst, "deadbeef"); !errors.Is(err, anim.ErrChecksumMismatch) {
		t.Errorf("bad checksum err = %v, want ErrChecksumMismatch", err)
	}
	assertNoLeftoverFiles(t, tmp)
}

func TestDownloadToolchainRedirectValidation(t *testing.T) {
	t.Parallel()

	t.Run("allowed github to objects redirect succeeds", func(t *testing.T) {
		t.Parallel()
		dst := filepath.Join(t.TempDir(), "ok.tar.gz")
		svc := anim.New(anim.Deps{
			HomeDir: t.TempDir(),
			HTTP: &fakeHTTP{fn: func(req *http.Request) (*http.Response, error) {
				if req.URL.Hostname() == "github.com" {
					return redirectResp(req, "https://objects.githubusercontent.com/file.tar.gz"), nil
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok-bytes")), Header: make(http.Header), Request: req}, nil
			}},
		})
		if _, err := svc.DownloadToolchain(context.Background(), anim.WASISDKURL, dst, ""); err != nil {
			t.Fatalf("allowed redirect failed: %v", err)
		}
	})

	for _, tc := range []struct {
		name     string
		location string
	}{
		{"disallowed redirect host", "https://evil.example.com/payload.tar.gz"},
		{"https to http downgrade", "http://objects.githubusercontent.com/file.tar.gz"},
		{"redirect loop", anim.WASISDKURL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dst := filepath.Join(t.TempDir(), "bad.tar.gz")
			svc := anim.New(anim.Deps{
				HomeDir: t.TempDir(),
				HTTP: &fakeHTTP{fn: func(req *http.Request) (*http.Response, error) {
					return redirectResp(req, tc.location), nil
				}},
			})
			if _, err := svc.DownloadToolchain(context.Background(), anim.WASISDKURL, dst, ""); !errors.Is(err, anim.ErrUnsafeURL) {
				t.Errorf("%s err = %v, want ErrUnsafeURL", tc.name, err)
			}
		})
	}
}

func TestBuildHyprimateRejectsUnsafeRepoRef(t *testing.T) {
	t.Parallel()

	svc := anim.New(anim.Deps{
		HomeDir:  t.TempDir(),
		Runner:   &fakeBuildRunner{},
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
	for _, ref := range []string{"--upload-pack=evil", "main:refs/heads/x", "a..b", "/leading"} {
		if _, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{RepoRef: ref})); !errors.Is(err, anim.ErrInvalidConfig) {
			t.Errorf("unsafe ref %q err = %v, want ErrInvalidConfig", ref, err)
		}
	}
}

func redirectResp(req *http.Request, loc string) *http.Response {
	h := make(http.Header)
	h.Set("Location", loc)
	return &http.Response{
		StatusCode: http.StatusFound,
		Body:       io.NopCloser(strings.NewReader("")),
		Header:     h,
		Request:    req,
	}
}

func assertNoLeftoverFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir %s: %v", dir, err)
	}
	if len(entries) != 0 {
		t.Errorf("expected no leftover destination or .tmp files in %s, got %d entries", dir, len(entries))
	}
}

func TestBuildHyprimateInPlaceCMakeInstall(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := anim.New(anim.Deps{
		HomeDir: home,
		Runner: &fakeBuildRunner{
			installSOPath: filepath.Join(home, ".local", "share", "kaiki", "hyprimate", "hyprimate.so"),
			hyprOut:       "Hyprland 0.57.2 built from branch main at commit 11cbc6c577b84ffb (tag: v0.57.2)\nVersion ABI string: 11cbc6c577b84ffb_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6\n",
		},
		HTTP:     &fakeHTTP{},
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})

	res, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{}))
	if err != nil {
		t.Fatalf("BuildHyprimate in-place cmake install: %v", err)
	}
	data, err := os.ReadFile(svc.SOPath())
	if err != nil || string(data) != "installed-hyprimate-elf" {
		t.Fatalf("installed hyprimate.so = (%q, %v), want installed-hyprimate-elf", string(data), err)
	}
	if res.Stamp.SOSHA256 == "" || res.Stamp.ABIHash == "" {
		t.Errorf("incomplete stamp: %+v", res.Stamp)
	}
}

func TestBuildHyprimateJobCapByMemoryAndOverride(t *testing.T) {
	t.Parallel()

	const gib = uint64(1024 * 1024 * 1024)
	hyprOut := "Hyprland 0.57.2 built from branch main at commit 11cbc6c577b84ffb (tag: v0.57.2)\nVersion ABI string: 11cbc6c577b84ffb_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6\n"

	for _, tc := range []struct {
		name    string
		mem     uint64
		cpus    int
		reqJobs int
		want    string
	}{
		{"4GiB caps at 1", 4 * gib, 8, 0, "1"},
		{"8GiB caps at 1", 8 * gib, 8, 0, "1"},
		{"14GiB caps at 2", 14 * gib, 8, 0, "2"},
		{"16GiB caps at 2", 16 * gib, 8, 0, "2"},
		{"24GiB caps at 3", 24 * gib, 8, 0, "3"},
		{"32GiB caps at 4", 32 * gib, 8, 0, "4"},
		{"32GiB clamped to 2 CPUs", 32 * gib, 2, 0, "2"},
		{"unknown mem defaults to 2", 0, 8, 0, "2"},
		{"explicit jobs=3 overrides auto", 8 * gib, 8, 3, "3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runner := &fakeBuildRunner{createSO: true, hyprOut: hyprOut}
			svc := anim.New(anim.Deps{
				HomeDir:       t.TempDir(),
				Runner:        runner,
				HTTP:          &fakeHTTP{},
				LookPath:      func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
				MemTotalBytes: func() uint64 { return tc.mem },
				NumCPU:        func() int { return tc.cpus },
			})
			if _, err := svc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{Jobs: tc.reqJobs})); err != nil {
				t.Fatalf("BuildHyprimate: %v", err)
			}
			gotJobs := findCmakeBuildJobs(t, runner.calls)
			if gotJobs != tc.want {
				t.Errorf("cmake --build jobs = %q, want %q", gotJobs, tc.want)
			}
		})
	}

	negSvc := anim.New(anim.Deps{
		HomeDir:  t.TempDir(),
		Runner:   &fakeBuildRunner{},
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
	if _, err := negSvc.BuildHyprimate(context.Background(), stubBuildOptions(anim.BuildOptions{Jobs: -1})); !errors.Is(err, anim.ErrInvalidConfig) {
		t.Errorf("Jobs=-1 err = %v, want ErrInvalidConfig", err)
	}
}

func findCmakeBuildJobs(t *testing.T, calls [][]string) string {
	t.Helper()
	for _, c := range calls {
		if len(c) >= 2 && c[0] == "cmake" && c[1] == "--build" {
			idx := slices.Index(c, "--parallel")
			if idx < 0 || idx+1 >= len(c) {
				t.Fatalf("cmake --build missing explicit --parallel <N>: %v", c)
			}
			return c[idx+1]
		}
	}
	t.Fatalf("cmake --build call not found in %v", calls)
	return ""
}

func assertCmakeConfigureAndInstall(t *testing.T, calls [][]string) {
	t.Helper()
	var configureIdx, buildIdx, installIdx = -1, -1, -1
	for i, c := range calls {
		if len(c) < 2 || c[0] != "cmake" {
			continue
		}
		if c[1] == "-S" {
			joined := strings.Join(c, " ")
			wantFlags := []string{
				"-DBUILD_TESTING=OFF",
				"-DHYPRIMATE_COMPOSITORS=hyprland",
				"-DCMAKE_INSTALL_PREFIX=",
				"-DCMAKE_INSTALL_LIBDIR=.",
				"-DCMAKE_INSTALL_DATADIR=",
				"-DWASI_SDK_PATH=",
				"-DWASMTIME_ROOT=",
				"-DWASMTIME_DIR=",
				"-Wl,-rpath,",
			}
			for _, flag := range wantFlags {
				if !strings.Contains(joined, flag) {
					t.Errorf("cmake configure call missing %s: %v", flag, c)
				}
			}
			configureIdx = i
		}
		if c[1] == "--build" {
			if !slices.Contains(c, "--target") || !slices.Contains(c, "hyprimate") {
				t.Errorf("cmake --build must target hyprimate: %v", c)
			}
			idx := slices.Index(c, "--parallel")
			if idx < 0 || idx+1 >= len(c) {
				t.Errorf("cmake --build must pass bounded --parallel <N>: %v", c)
			}
			buildIdx = i
		}
		if c[1] == "--install" {
			installIdx = i
		}
	}
	if configureIdx < 0 || buildIdx <= configureIdx || installIdx <= buildIdx {
		t.Errorf("expected cmake configure -> --build -> --install order, got indices (%d, %d, %d) in %v",
			configureIdx, buildIdx, installIdx, calls)
	}
}
