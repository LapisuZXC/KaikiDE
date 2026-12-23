package deploy

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	maxPackEntries = 4096
	maxPackBytes   = 1 << 30
)

type packExportEntry struct {
	relPath string
	data    []byte
}

func isPackArchivePath(p string) bool {
	lower := strings.ToLower(strings.TrimSpace(p))
	return strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
}

func stripPackArchiveExt(base string) string {
	lower := strings.ToLower(base)
	for _, suffix := range []string{".kaiki-pack.tar.gz", ".tar.gz", ".tgz"} {
		if strings.HasSuffix(lower, suffix) {
			return base[:len(base)-len(suffix)]
		}
	}
	return base
}

func preparePackRoot(rawPath string) (string, string, string, func(), error) {
	noop := func() {}
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", "", "", noop, fmt.Errorf("%w: empty path", ErrInvalidPack)
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", "", "", noop, fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", "", "", noop, fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	if info.IsDir() {
		rootReal, dirErr := resolvePackRoot(abs)
		if dirErr != nil {
			return "", "", "", noop, dirErr
		}
		return rootReal, rootReal, filepath.Base(rootReal), noop, nil
	}
	if !isPackArchivePath(abs) {
		return "", "", "", noop, fmt.Errorf("%w: %s is neither a directory nor a .tar.gz archive", ErrInvalidPack, abs)
	}
	return prepareArchivePackRoot(abs)
}

func prepareArchivePackRoot(abs string) (string, string, string, func(), error) {
	noop := func() {}
	tmpDir, err := os.MkdirTemp("", "kaiki-pack-*")
	if err != nil {
		return "", "", "", noop, fmt.Errorf("create temp pack dir: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	if err := extractPackArchive(abs, tmpDir); err != nil {
		cleanup()
		return "", "", "", noop, err
	}
	rootReal, err := unwrapExtractedPackDir(tmpDir)
	if err != nil {
		cleanup()
		return "", "", "", noop, err
	}
	label := stripPackArchiveExt(filepath.Base(abs))
	return rootReal, abs, label, cleanup, nil
}

func unwrapExtractedPackDir(tmpDir string) (string, error) {
	realTmp, err := filepath.EvalSymlinks(tmpDir)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	// pack.yaml still marks the pack root, so a 0.1 archive unwraps and is
	// then refused with a message that names the file, not a vague layout error.
	for _, manifest := range []string{"pack.json", "pack.yaml"} {
		if _, err := os.Stat(filepath.Join(realTmp, manifest)); err == nil {
			return realTmp, nil
		}
	}
	entries, err := os.ReadDir(realTmp)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	var nonHidden []os.DirEntry
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			nonHidden = append(nonHidden, e)
		}
	}
	// A lone packs/ is the layout of a shared repository, not a wrapper:
	// stripping it would hide every pack from --pack.
	if len(nonHidden) == 1 && nonHidden[0].IsDir() && nonHidden[0].Name() != repoPacksDir {
		return filepath.Join(realTmp, nonHidden[0].Name()), nil
	}
	return realTmp, nil
}

func extractPackArchive(archivePath, dstDir string) error {
	f, err := os.Open(filepath.Clean(archivePath))
	if err != nil {
		return fmt.Errorf("%w: open archive: %w", ErrInvalidPack, err)
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%w: invalid gzip archive: %w", ErrInvalidPack, err)
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	var totalBytes int64
	entries := 0
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: read tar header: %w", ErrInvalidPack, err)
		}
		entries++
		if entries > maxPackEntries {
			return fmt.Errorf("%w: archive exceeds max entries (%d)", ErrInvalidPack, maxPackEntries)
		}
		if err := extractPackTarEntry(tr, hdr, dstDir, &totalBytes); err != nil {
			return err
		}
	}
	return nil
}

func extractPackTarEntry(tr *tar.Reader, hdr *tar.Header, dstDir string, totalBytes *int64) error {
	if isIgnoredTarHeader(hdr.Typeflag) {
		return nil
	}
	rel, err := cleanPackTarPath(hdr.Name)
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	target, err := resolveSafeTarTarget(dstDir, rel, hdr.Name)
	if err != nil {
		return err
	}
	switch hdr.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, 0o750)
	case tar.TypeReg:
		return writeTarRegularFile(tr, target, totalBytes)
	default:
		return fmt.Errorf("%w: unsupported archive entry type for %s", ErrInvalidPack, hdr.Name)
	}
}

func isIgnoredTarHeader(flag byte) bool {
	return flag == tar.TypeXHeader || flag == tar.TypeXGlobalHeader || flag == tar.TypeGNULongName || flag == tar.TypeGNULongLink
}

func resolveSafeTarTarget(dstDir, rel, origName string) (string, error) {
	target := filepath.Join(dstDir, filepath.FromSlash(rel))
	checkRel, relErr := filepath.Rel(dstDir, target)
	if relErr != nil || checkRel == ".." || strings.HasPrefix(checkRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: path escapes pack root: %s", ErrInvalidPack, origName)
	}
	return target, nil
}

func writeTarRegularFile(tr *tar.Reader, target string, totalBytes *int64) error {
	remaining := maxPackBytes - *totalBytes
	if remaining < 0 {
		return fmt.Errorf("%w: archive exceeds max uncompressed size", ErrInvalidPack)
	}
	data, err := io.ReadAll(io.LimitReader(tr, remaining+1))
	if err != nil {
		return fmt.Errorf("%w: read tar file %s: %w", ErrInvalidPack, target, err)
	}
	*totalBytes += int64(len(data))
	if *totalBytes > maxPackBytes {
		return fmt.Errorf("%w: archive exceeds max uncompressed size", ErrInvalidPack)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return fmt.Errorf("create dir for %s: %w", target, err)
	}
	return os.WriteFile(filepath.Clean(target), data, 0o600)
}

func cleanPackTarPath(raw string) (string, error) {
	if raw == "" || strings.ContainsRune(raw, '\\') {
		return "", fmt.Errorf("%w: invalid tar entry path %q", ErrInvalidPack, raw)
	}
	if hasControlChar(raw) {
		return "", controlCharError(raw)
	}
	trimmed := strings.TrimPrefix(raw, "./")
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" || trimmed == "." {
		return ".", nil
	}
	if strings.HasPrefix(trimmed, "/") {
		return "", fmt.Errorf("%w: absolute path in archive: %s", ErrInvalidPack, raw)
	}
	cleaned := path.Clean(trimmed)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, ":") {
		return "", fmt.Errorf("%w: unsafe archive path: %s", ErrInvalidPack, raw)
	}
	return cleaned, nil
}

func writePackArchive(outPath string, entries []packExportEntry) error {
	cleanOut := filepath.Clean(outPath)
	dir := filepath.Dir(cleanOut)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create archive dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".kaiki-pack-*.tar.gz.tmp")
	if err != nil {
		return fmt.Errorf("create temp archive: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := writePackTarGzStream(tmp, entries); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close export archive: %w", err)
	}
	if err := os.Rename(tmpName, cleanOut); err != nil {
		return fmt.Errorf("finalize export archive: %w", err)
	}
	cleanup = false
	return nil
}

func writePackTarGzStream(w io.Writer, entries []packExportEntry) error {
	gw := gzip.NewWriter(w)
	tw := tar.NewWriter(gw)
	modTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	sorted := slices.Clone(entries)
	slices.SortFunc(sorted, func(a, b packExportEntry) int {
		return strings.Compare(a.relPath, b.relPath)
	})
	for _, e := range sorted {
		hdr := &tar.Header{
			Name:    e.relPath,
			Mode:    0o644,
			Size:    int64(len(e.data)),
			ModTime: modTime,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			_ = tw.Close()
			_ = gw.Close()
			return fmt.Errorf("write tar header %s: %w", e.relPath, err)
		}
		if _, err := tw.Write(e.data); err != nil {
			_ = tw.Close()
			_ = gw.Close()
			return fmt.Errorf("write tar body %s: %w", e.relPath, err)
		}
	}
	if err := tw.Close(); err != nil {
		_ = gw.Close()
		return fmt.Errorf("close tar writer: %w", err)
	}
	if err := gw.Close(); err != nil {
		return fmt.Errorf("close gzip writer: %w", err)
	}
	return nil
}

func writePackDirectory(outDir string, entries []packExportEntry) error {
	cleanDir := filepath.Clean(outDir)
	if err := os.MkdirAll(cleanDir, 0o750); err != nil {
		return fmt.Errorf("create pack dir: %w", err)
	}
	for _, e := range entries {
		dst := filepath.Join(cleanDir, filepath.FromSlash(e.relPath))
		if err := writeAtomic(dst, e.data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
