package calendar

import "github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"

func writeFileAtomic(path string, data []byte) error {
	return atomicfile.Write(path, data, 0o600)
}
