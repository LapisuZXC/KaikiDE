package calendar

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/renameio/v2"
)

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}
	return renameio.WriteFile(path, data, 0o600)
}
