// Package configs embeds built-in themes and templates into the binary via go:embed.
package configs

import "embed"

// Themes holds built-in theme definitions (configs/themes/*.json).
//
//go:embed themes/*.json
var Themes embed.FS

// Templates holds built-in app theme templates (configs/templates/*.tmpl).
//
//go:embed templates/*.tmpl
var Templates embed.FS

// Defaults holds built-in starter desktop configs installed when absent (configs/defaults/*/*).
//
//go:embed defaults/*/*
var Defaults embed.FS

// Logos holds built-in fastfetch logos (configs/logos/*.png): line masks that kaiki
// tints to the theme's accent when it writes the fastfetch config.
//
//go:embed logos/*.png
var Logos embed.FS

// Moved holds the themes that left the binary for kaiki-theme-base, with their
// logos. They are not offered; a machine that used one keeps it. moved/former has
// the definition a release before shipped, to tell an old copy from an edited one.
//
//go:embed moved/themes/*.json moved/former/*.json moved/logos/*.png
var Moved embed.FS
