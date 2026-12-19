// Package assets manages KaikiDE's local wallpaper catalog, image validation, and deduplicated import.
package assets

import (
	"errors"
	"strings"
)

const (
	defaultMaxBytes  = 40 * 1024 * 1024
	defaultMinWidth  = 1920
	defaultMinHeight = 1080
)

// Domain sentinel errors returned by Service operations.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrInvalidAsset    = errors.New("invalid asset")
	ErrTooLarge        = errors.New("asset too large")
	ErrNotFound        = errors.New("asset not found")
)

// Deps configures external paths and limits for Service.
type Deps struct {
	DataDir             string
	SystemWallpapersDir string
	FallbackDir         string
	MaxBytes            int64
}

// Service manages local wallpaper discovery and validated import.
type Service struct {
	dataDir             string
	systemWallpapersDir string
	fallbackDir         string
	maxBytes            int64
}

// New constructs an assets Service from Deps with sensible defaults.
func New(deps Deps) *Service {
	maxBytes := deps.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	return &Service{
		dataDir:             deps.DataDir,
		systemWallpapersDir: deps.SystemWallpapersDir,
		fallbackDir:         deps.FallbackDir,
		maxBytes:            maxBytes,
	}
}

func validateThemeID(themeID string) error {
	if themeID == "" || themeID == "." || themeID == ".." ||
		strings.Contains(themeID, "..") ||
		strings.ContainsAny(themeID, "/\\\x00") ||
		strings.TrimSpace(themeID) != themeID {
		return ErrInvalidArgument
	}
	return nil
}

func isASCIIAlphaNum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}
