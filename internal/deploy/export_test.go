package deploy

import "time"

// CorePackages is the list the PKGBUILD is compared with.
func CorePackages() []string { return corePackages() }

// SetLockWait sets how long a run waits for another.
func (s *Service) SetLockWait(d time.Duration) { s.lockWait = d }

// SetFontCacheWait sets how long a run lets fc-cache take.
func (s *Service) SetFontCacheWait(d time.Duration) { s.fontCacheWait = d }

// BeforeStage has fn called before each stage of a pack apply, switch or removal.
// An error from it leaves the run as a kill at that point would.
func (s *Service) BeforeStage(fn func(stage string) error) { s.beforeStage = fn }
