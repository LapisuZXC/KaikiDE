package plugin

import "fmt"

const (
	minServiceMemory = 16
	maxServiceMemory = 1024
	defServiceMemory = 128
)

// Service is a program that works in the background for as long as the plugin
// is on and the session lasts (api 2).
type Service struct {
	// Run is an argument list, without a shell.
	Run []string `json:"run"`
	// Memory is the most it may use, in MiB, with all that it starts.
	Memory int `json:"memory,omitempty"`
}

// MemoryMiB is the memory limit, with the default for a manifest without one.
func (s Service) MemoryMiB() int {
	if s.Memory == 0 {
		return defServiceMemory
	}
	return s.Memory
}

func validateService(s *Service) error {
	if s == nil {
		return nil
	}
	if s.Memory != 0 && (s.Memory < minServiceMemory || s.Memory > maxServiceMemory) {
		return fmt.Errorf("%w: service memory: want %d to %d MiB", ErrInvalid, minServiceMemory, maxServiceMemory)
	}
	return checkRun("service run", s.Run)
}
