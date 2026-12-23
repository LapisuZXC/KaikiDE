package calendar

import "github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"

func (s *Service) write(path string, data []byte) error {
	if s.deps.DryRun {
		return nil
	}
	return atomicfile.Write(path, data, 0o600)
}
