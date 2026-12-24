package deploy

import "time"

// CorePackages is the list the PKGBUILD is compared with.
func CorePackages() []string { return corePackages() }

// SetLockWait sets how long a run waits for another.
func (s *Service) SetLockWait(d time.Duration) { s.lockWait = d }

// BeforeStage has fn called before each stage of a pack removal, and before the
// "record" of a pack apply. An error from
// it leaves the run as a kill at that point would.
func (s *Service) BeforeStage(fn func(stage string) error) { s.beforeStage = fn }
