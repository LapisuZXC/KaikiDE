package anim

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

const (
	// HyprimateRepoURL is the official hyprimate plugin repository.
	HyprimateRepoURL = "https://github.com/JustinBacher/hyprimate.git"
	// WASISDKURL points to the WASI SDK 25.0 archive for building hyprimate WASM animations in user-space.
	WASISDKURL = "https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-25/wasi-sdk-25.0-x86_64-linux.tar.gz"
	// WasmtimeURL points to Wasmtime 51.0.0 C API linked with RPATH into hyprimate.so.
	WasmtimeURL = "https://github.com/bytecodealliance/wasmtime/releases/download/v51.0.0/wasmtime-v51.0.0-x86_64-linux-c-api.tar.xz"

	// HyprimateRef pins the upstream commit verified against Hyprland 0.57 so an upstream
	// change never reaches users untested. Bump it only after a live build and run.
	HyprimateRef = "183a8bf42e60930ecc4934f02ac0d29c6c47da44"
	// WASISDKSHA256 pins the WASI SDK archive: the HTTPS allowlist alone does not protect
	// against a replaced release asset.
	WASISDKSHA256 = "52640dde13599bf127a95499e61d6d640256119456d1af8897ab6725bcf3d89c"
	// WasmtimeSHA256 pins the Wasmtime C API archive for the same reason.
	WasmtimeSHA256 = "515694e57d8b376f536280a7343a69b976e83d1ce6fb57bdb87c658b18b356d3"
)

// hyprimatePatch is ours, against HyprimateRef: the effects play for a floating window as it
// opens, a window with an animation of its own by a window rule keeps that one, and a window
// that fills the screen closes with the effect in every style.
//
//go:embed patches/hyprimate.patch
var hyprimatePatch []byte

var (
	hyprVersionTagRe     = regexp.MustCompile(`v\d+\.\d+\.\d+`)
	hyprVersionCommitRe  = regexp.MustCompile(`commit\s+([0-9a-fA-F]{7,40})`)
	hyprVersionABIHashRe = regexp.MustCompile(`(?m)^Version ABI string:\s*(\S+)`)
	safeGitRefRe         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
)

// BuildOptions controls reproducible user-space hyprimate.so builds.
// Empty RepoRef and checksums fall back to the pinned defaults.
type BuildOptions struct {
	Force          bool
	RepoRef        string
	Jobs           int
	WASISDKSHA256  string
	WasmtimeSHA256 string
}

// BuildResult describes the built hyprimate.so artifact and recorded abi.json stamp.
type BuildResult struct {
	Stamp           ABIStamp `json:"stamp"`
	ReusedToolchain bool     `json:"reused_toolchain"`
	RestartRequired bool     `json:"restart_required,omitempty"`
}

// BuildHyprimate reproducibly builds hyprimate.so in user-space (~/.local/share/kaiki/hyprimate/) and writes abi.json.
func (s *Service) BuildHyprimate(ctx context.Context, opts BuildOptions) (BuildResult, error) {
	if s.deps.Runner == nil {
		return BuildResult{}, fmt.Errorf("%w: command runner is not configured", ErrBuildFailed)
	}
	baseDir := s.HyprimateDir()
	if baseDir == "" {
		return BuildResult{}, fmt.Errorf("%w: data directory is not configured", ErrBuildFailed)
	}
	ref, err := normalizeRepoRef(opts.RepoRef)
	if err != nil {
		return BuildResult{}, err
	}
	jobs, err := s.resolveBuildJobs(opts.Jobs)
	if err != nil {
		return BuildResult{}, err
	}
	if err := s.checkBuildPrereqs(ctx); err != nil {
		return BuildResult{}, err
	}

	wasiDir, wasmtimeDir, reused, err := s.ensureToolchain(ctx, baseDir, opts)
	if err != nil {
		return BuildResult{}, err
	}

	srcDir := filepath.Join(baseDir, "src")
	if err := s.syncHyprimateRepo(ctx, srcDir, ref); err != nil {
		return BuildResult{}, err
	}
	builtSO, err := s.compileHyprimate(ctx, baseDir, srcDir, wasiDir, wasmtimeDir, jobs)
	if err != nil {
		return BuildResult{}, err
	}
	return s.installArtifactAndStamp(ctx, builtSO, reused)
}

func normalizeRepoRef(ref string) (string, error) {
	if ref == "" {
		return HyprimateRef, nil
	}
	if strings.Contains(ref, "..") || !safeGitRefRe.MatchString(ref) {
		return "", fmt.Errorf("%w: unsafe git ref %q", ErrInvalidConfig, ref)
	}
	return ref, nil
}

func (s *Service) installArtifactAndStamp(ctx context.Context, builtSO string, reused bool) (BuildResult, error) {
	soPath := s.SOPath()
	if filepath.Clean(builtSO) != filepath.Clean(soPath) {
		if err := copyFileAtomic(builtSO, soPath); err != nil {
			return BuildResult{}, fmt.Errorf("%w: install hyprimate.so: %w", ErrBuildFailed, err)
		}
	}
	soHash, err := ComputeFileSHA256(soPath)
	if err != nil {
		return BuildResult{}, fmt.Errorf("%w: hash hyprimate.so: %w", ErrBuildFailed, err)
	}
	ver, err := s.detectInstalledOrRunningVersion(ctx)
	if err != nil {
		return BuildResult{}, err
	}
	stamp := ABIStamp{
		HyprlandTag:    ver.Tag,
		HyprlandCommit: ver.Commit,
		ABIHash:        ver.ABIHash,
		SOPath:         soPath,
		SOSHA256:       soHash,
		BuiltAt:        s.deps.Now().UTC().Format(time.RFC3339),
	}
	if err := writeABIStamp(s.ABIStampPath(), stamp); err != nil {
		return BuildResult{}, fmt.Errorf("%w: write abi.json: %w", ErrBuildFailed, err)
	}
	restartRequired := false
	if s.deps.Hypr != nil {
		if running, verErr := s.deps.Hypr.Version(ctx); verErr == nil && compareABI(stamp, running) != "" {
			restartRequired = true
		}
	}
	return BuildResult{Stamp: stamp, ReusedToolchain: reused, RestartRequired: restartRequired}, nil
}

func (s *Service) checkBuildPrereqs(ctx context.Context) error {
	for _, bin := range []string{"git", "cmake", "make", "c++", "pkg-config", "tar"} {
		if _, err := s.deps.LookPath(bin); err != nil {
			return fmt.Errorf("%w: required tool %q not found in PATH", ErrMissingDependency, bin)
		}
	}
	if _, stderr, err := s.deps.Runner.Run(ctx, "pkg-config", "--exists", "hyprland"); err != nil {
		return fmt.Errorf("%w: hyprland headers (pkg-config hyprland): %s (%w)", ErrMissingDependency, strings.TrimSpace(stderr), err)
	}
	return nil
}

func (s *Service) ensureToolchain(ctx context.Context, baseDir string, opts BuildOptions) (wasiDir, wasmtimeDir string, reused bool, err error) {
	tcDir := filepath.Join(baseDir, "toolchain")
	wasiDir = filepath.Join(tcDir, "wasi-sdk")
	wasmtimeDir = filepath.Join(tcDir, "wasmtime")

	if !opts.Force && fileExists(filepath.Join(wasiDir, "bin", "clang")) && fileExists(filepath.Join(wasmtimeDir, "lib", "libwasmtime.so")) {
		return wasiDir, wasmtimeDir, true, nil
	}
	dlDir := filepath.Join(baseDir, "downloads")
	if err := s.fetchAndExtractToolchain(ctx, WASISDKURL, filepath.Join(dlDir, "wasi-sdk.tar.gz"), wasiDir, orDefault(opts.WASISDKSHA256, WASISDKSHA256)); err != nil {
		return "", "", false, err
	}
	if err := s.fetchAndExtractToolchain(ctx, WasmtimeURL, filepath.Join(dlDir, "wasmtime.tar.xz"), wasmtimeDir, orDefault(opts.WasmtimeSHA256, WasmtimeSHA256)); err != nil {
		return "", "", false, err
	}
	return wasiDir, wasmtimeDir, false, nil
}

func (s *Service) fetchAndExtractToolchain(ctx context.Context, rawURL, archivePath, dstDir, expectedSHA256 string) error {
	if _, err := s.DownloadToolchain(ctx, rawURL, archivePath, expectedSHA256); err != nil {
		return err
	}
	if err := os.RemoveAll(dstDir); err != nil {
		return fmt.Errorf("%w: clean %s: %w", ErrBuildFailed, dstDir, err)
	}
	if err := os.MkdirAll(dstDir, 0o750); err != nil {
		return fmt.Errorf("%w: mkdir %s: %w", ErrBuildFailed, dstDir, err)
	}
	if _, stderr, err := s.deps.Runner.Run(ctx, "tar", "-xf", archivePath, "-C", dstDir, "--strip-components=1"); err != nil {
		return fmt.Errorf("%w: extract %s: %s (%w)", ErrBuildFailed, filepath.Base(archivePath), strings.TrimSpace(stderr), err)
	}
	return nil
}

func (s *Service) syncHyprimateRepo(ctx context.Context, srcDir, ref string) error {
	if !fileExists(filepath.Join(srcDir, ".git")) {
		if err := os.MkdirAll(srcDir, 0o750); err != nil {
			return fmt.Errorf("%w: mkdir src: %w", ErrBuildFailed, err)
		}
		if _, stderr, err := s.deps.Runner.Run(ctx, "git", "init", srcDir); err != nil {
			return fmt.Errorf("%w: git init: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
		}
		if _, stderr, err := s.deps.Runner.Run(ctx, "git", "-C", srcDir, "remote", "add", "origin", HyprimateRepoURL); err != nil {
			return fmt.Errorf("%w: git remote add: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
		}
	}
	if _, stderr, err := s.deps.Runner.Run(ctx, "git", "-C", srcDir, "fetch", "--depth", "1", "origin", ref); err != nil {
		return fmt.Errorf("%w: git fetch: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
	}
	if _, stderr, err := s.deps.Runner.Run(ctx, "git", "-C", srcDir, "checkout", "--force", "FETCH_HEAD"); err != nil {
		return fmt.Errorf("%w: git checkout: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
	}
	if ref != HyprimateRef {
		return nil // The patch fits the pinned commit only.
	}
	return s.patchHyprimate(ctx, srcDir)
}

func (s *Service) patchHyprimate(ctx context.Context, srcDir string) error {
	// In .git, where the next checkout does not see it.
	path := filepath.Join(srcDir, ".git", "kaiki.patch")
	if err := os.WriteFile(path, hyprimatePatch, 0o600); err != nil {
		return fmt.Errorf("%w: write patch: %w", ErrBuildFailed, err)
	}
	if _, stderr, err := s.deps.Runner.Run(ctx, "git", "-C", srcDir, "apply", path); err != nil {
		return fmt.Errorf("%w: git apply: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
	}
	return nil
}

func (s *Service) compileHyprimate(ctx context.Context, baseDir, srcDir, wasiDir, wasmtimeDir string, jobs int) (string, error) {
	buildDir := filepath.Join(srcDir, "build")
	// Clean buildDir before configure so CMakeCache.txt never keeps stale Hyprland headers after pacman -Syu.
	if err := os.RemoveAll(buildDir); err != nil {
		return "", fmt.Errorf("%w: clean build dir: %w", ErrBuildFailed, err)
	}
	wasmtimeLib := filepath.Join(wasmtimeDir, "lib")
	rpathFlag := "-Wl,-rpath," + wasmtimeLib
	cmakeArgs := []string{
		"-S", srcDir,
		"-B", buildDir,
		"-DCMAKE_BUILD_TYPE=Release",
		"-DBUILD_TESTING=OFF",
		"-DHYPRIMATE_COMPOSITORS=hyprland",
		"-DCMAKE_INSTALL_PREFIX=" + baseDir,
		"-DCMAKE_INSTALL_LIBDIR=.",
		"-DCMAKE_INSTALL_DATADIR=" + filepath.Join(baseDir, "share"),
		"-DWASI_SDK_PATH=" + wasiDir,
		"-DWASMTIME_ROOT=" + wasmtimeDir,
		"-DWASMTIME_DIR=" + wasmtimeDir,
		"-DCMAKE_BUILD_RPATH=" + wasmtimeLib,
		"-DCMAKE_SHARED_LINKER_FLAGS=" + rpathFlag,
	}
	if _, stderr, err := s.deps.Runner.Run(ctx, "cmake", cmakeArgs...); err != nil {
		return "", fmt.Errorf("%w: cmake configure: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
	}
	// Cap parallel C++ compilation to avoid OOM kills on laptops when building heavy templates.
	if _, stderr, err := s.deps.Runner.Run(ctx, "cmake", "--build", buildDir, "--target", "hyprimate", "--parallel", strconv.Itoa(jobs)); err != nil {
		return "", fmt.Errorf("%w: cmake build: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
	}
	if _, stderr, err := s.deps.Runner.Run(ctx, "cmake", "--install", buildDir); err != nil {
		return "", fmt.Errorf("%w: cmake install: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
	}
	for _, cand := range []string{s.SOPath(), filepath.Join(buildDir, "hyprimate.so"), filepath.Join(srcDir, "hyprimate.so")} {
		if cand != "" && fileExists(cand) {
			return cand, nil
		}
	}
	return "", fmt.Errorf("%w: compiled hyprimate.so not found in %s", ErrBuildFailed, buildDir)
}

func (s *Service) resolveBuildJobs(requested int) (int, error) {
	if requested < 0 {
		return 0, fmt.Errorf("%w: jobs must be >= 0", ErrInvalidConfig)
	}
	if requested > 0 {
		return requested, nil
	}
	jobs := autoJobsFromMemory(s.deps.MemTotalBytes())
	if cpus := s.deps.NumCPU(); cpus > 0 && jobs > cpus {
		jobs = cpus
	}
	if jobs < 1 {
		return 1, nil
	}
	return jobs, nil
}

func autoJobsFromMemory(memBytes uint64) int {
	if memBytes == 0 {
		return 2
	}
	memGiB := memBytes / (1024 * 1024 * 1024)
	switch {
	case memGiB <= 8:
		return 1
	case memGiB <= 16:
		return 2
	case memGiB <= 24:
		return 3
	default:
		return 4
	}
}

func readLinuxMemTotalBytes() uint64 {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		rest, ok := strings.CutPrefix(line, "MemTotal:")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return 0
		}
		kb, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0
		}
		return kb * 1024
	}
	return 0
}

// detectInstalledOrRunningVersion prefers the installed Hyprland binary so stamps match new headers after pacman -Syu.
func (s *Service) detectInstalledOrRunningVersion(ctx context.Context) (hypripc.VersionInfo, error) {
	if s.deps.Runner != nil {
		if ver, err := s.detectInstalledHyprlandVersion(ctx); err == nil {
			return ver, nil
		}
	}
	if s.deps.Hypr != nil {
		if ver, err := s.deps.Hypr.Version(ctx); err == nil && strings.TrimSpace(ver.Tag) != "" {
			return ver, nil
		}
	}
	return s.detectInstalledHyprlandVersion(ctx)
}

func (s *Service) detectHyprlandVersion(ctx context.Context) (hypripc.VersionInfo, error) {
	if s.deps.Hypr != nil {
		if ver, err := s.deps.Hypr.Version(ctx); err == nil && strings.TrimSpace(ver.Tag) != "" {
			return ver, nil
		}
	}
	return s.detectInstalledHyprlandVersion(ctx)
}

func (s *Service) detectInstalledHyprlandVersion(ctx context.Context) (hypripc.VersionInfo, error) {
	if s.deps.Runner == nil {
		return hypripc.VersionInfo{}, fmt.Errorf("%w: command runner is not configured", ErrBuildFailed)
	}
	stdout, stderr, err := s.deps.Runner.Run(ctx, "Hyprland", "--version")
	if err != nil {
		return hypripc.VersionInfo{}, fmt.Errorf("%w: detect hyprland version: %s (%w)", ErrBuildFailed, strings.TrimSpace(stderr), err)
	}
	tag := hyprVersionTagRe.FindString(stdout)
	if tag == "" {
		return hypripc.VersionInfo{}, fmt.Errorf("%w: cannot parse Hyprland version from %q", ErrBuildFailed, strings.TrimSpace(stdout))
	}
	commit := ""
	if m := hyprVersionCommitRe.FindStringSubmatch(stdout); len(m) == 2 {
		commit = m[1]
	}
	abiHash := ""
	if m := hyprVersionABIHashRe.FindStringSubmatch(stdout); len(m) == 2 {
		abiHash = m[1]
	}
	return hypripc.VersionInfo{Tag: tag, Commit: commit, ABIHash: abiHash}, nil
}

func writeABIStamp(path string, stamp ABIStamp) error {
	raw, err := json.MarshalIndent(stamp, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(raw, '\n'), 0o600)
}

func copyFileAtomic(src, dst string) error {
	data, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		return err
	}
	return writeFileAtomic(dst, data, 0o750)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
