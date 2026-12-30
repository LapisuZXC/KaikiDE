package anim

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// ABIStamp records the Hyprland version, ABI hash, and SHA-256 of hyprimate.so at build time.
type ABIStamp struct {
	HyprlandTag    string `json:"hyprland_tag"`
	HyprlandCommit string `json:"hyprland_commit"`
	ABIHash        string `json:"abi_hash,omitempty"`
	SOPath         string `json:"so_path"`
	SOSHA256       string `json:"so_sha256"`
	BuiltAt        string `json:"built_at"`
}

// Resolution describes the selected animation engine after ABI and artifact checks.
type Resolution struct {
	RequestedEngine Engine               `json:"requested_engine"`
	EffectiveEngine Engine               `json:"effective_engine"`
	Fallback        bool                 `json:"fallback"`
	FallbackReason  string               `json:"fallback_reason,omitempty"`
	SOPath          string               `json:"so_path,omitempty"`
	Stamp           *ABIStamp            `json:"stamp,omitempty"`
	HyprVersion     *hypripc.VersionInfo `json:"hypr_version,omitempty"`
	// GazeDir holds the installed effect packages; empty, the gaze style renders as swarm.
	GazeDir string `json:"gaze_dir,omitempty"`
	// GazeError says why the packages could not be installed.
	GazeError string `json:"gaze_error,omitempty"`
}

// ResolveEngine decides whether hyprimate can be loaded safely or falls back to native curves.
func (s *Service) ResolveEngine(ctx context.Context, cfg Config) Resolution {
	res := Resolution{
		RequestedEngine: cfg.Engine,
		EffectiveEngine: EngineNative,
		SOPath:          resolveSymlinkPath(s.SOPath()),
	}

	ver, verChecked, verErr := s.queryRunningVersion(ctx)
	if verChecked && verErr == nil {
		res.HyprVersion = &ver
	}

	if cfg.Engine == EngineNative {
		return res
	}

	stamp, reason := s.verifyHyprimateArtifact(res.SOPath)
	if stamp != nil {
		res.Stamp = stamp
	}
	if reason != "" {
		res.Fallback = true
		res.FallbackReason = reason
		return res
	}

	if verChecked {
		if verErr != nil {
			res.Fallback = true
			res.FallbackReason = fmt.Sprintf("hyprland version check failed: %v", verErr)
			return res
		}
		if mismatch := compareABI(*stamp, ver); mismatch != "" {
			res.Fallback = true
			res.FallbackReason = mismatch
			return res
		}
	}

	res.EffectiveEngine = EngineHyprimate
	return res
}

func resolveSymlinkPath(p string) string {
	if p == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved != "" {
		return resolved
	}
	return p
}

func (s *Service) queryRunningVersion(ctx context.Context) (hypripc.VersionInfo, bool, error) {
	if s.deps.Hypr != nil {
		ver, err := s.deps.Hypr.Version(ctx)
		return ver, true, err
	}
	if s.deps.Runner != nil {
		ver, err := s.detectHyprlandVersion(ctx)
		return ver, true, err
	}
	return hypripc.VersionInfo{}, false, nil
}

func (s *Service) verifyHyprimateArtifact(soPath string) (*ABIStamp, string) {
	if soPath == "" {
		return nil, "hyprimate data directory is not configured"
	}
	info, err := os.Stat(soPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "hyprimate.so not built"
		}
		return nil, fmt.Sprintf("cannot stat hyprimate.so: %v", err)
	}
	if !info.Mode().IsRegular() {
		return nil, "hyprimate.so is not a regular file"
	}

	stamp, err := ReadABIStamp(s.ABIStampPath())
	if err != nil {
		return nil, fmt.Sprintf("abi.json invalid or missing: %v", err)
	}
	if strings.TrimSpace(stamp.HyprlandTag) == "" || strings.TrimSpace(stamp.SOSHA256) == "" {
		return &stamp, "abi.json missing required hyprland_tag or so_sha256"
	}

	actualHash, err := ComputeFileSHA256(soPath)
	if err != nil {
		return &stamp, fmt.Sprintf("hash hyprimate.so: %v", err)
	}
	if !strings.EqualFold(actualHash, stamp.SOSHA256) {
		return &stamp, fmt.Sprintf("hyprimate.so sha256 mismatch (abi.json=%s, file=%s)", shortHash(stamp.SOSHA256), shortHash(actualHash))
	}
	return &stamp, ""
}

func compareABI(stamp ABIStamp, running hypripc.VersionInfo) string {
	if runningHash := strings.TrimSpace(running.ABIHash); runningHash != "" {
		stampHash := strings.TrimSpace(stamp.ABIHash)
		if stampHash == "" {
			return "abi stamp missing abi_hash (rebuild required)"
		}
		if !strings.EqualFold(stampHash, runningHash) {
			return fmt.Sprintf("abi hash mismatch: built for %s, running %s", shortABIHash(stampHash), shortABIHash(runningHash))
		}
	}

	wantTag := strings.TrimSpace(stamp.HyprlandTag)
	gotTag := strings.TrimSpace(running.Tag)
	if wantTag != gotTag {
		return fmt.Sprintf("abi mismatch: built for %s, running %s", wantTag, gotTag)
	}
	wantCommit := strings.TrimSpace(stamp.HyprlandCommit)
	gotCommit := strings.TrimSpace(running.Commit)
	if wantCommit != "" && gotCommit != "" && !strings.EqualFold(wantCommit, gotCommit) {
		return fmt.Sprintf("abi commit mismatch: built for %s (%s), running %s (%s)",
			wantTag, shortHash(wantCommit), gotTag, shortHash(gotCommit))
	}
	return ""
}

// ReadABIStamp reads and parses abi.json (rejecting JSON null and non-objects).
func ReadABIStamp(path string) (ABIStamp, error) {
	if path == "" {
		return ABIStamp{}, fmt.Errorf("%w: empty abi stamp path", ErrInvalidConfig)
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return ABIStamp{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ABIStamp{}, fmt.Errorf("%w: abi stamp %s must contain a JSON object", ErrInvalidConfig, path)
	}
	var st ABIStamp
	if err := json.Unmarshal(trimmed, &st); err != nil {
		return ABIStamp{}, err
	}
	return st, nil
}

// ComputeFileSHA256 hashes a file in a streaming manner without loading it all into memory.
func ComputeFileSHA256(path string) (string, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func shortABIHash(s string) string {
	if prefix, suffix, ok := strings.Cut(s, "_"); ok {
		return shortHash(prefix) + "_" + suffix
	}
	return shortHash(s)
}

func shortHash(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
