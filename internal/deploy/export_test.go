package deploy

// CorePackages is the list the PKGBUILD is compared with.
func CorePackages() []string { return corePackages() }

// BeforeStage has fn called before each stage of a pack removal. An error from
// it leaves the run as a kill at that point would.
func (s *Service) BeforeStage(fn func(stage string) error) { s.beforeStage = fn }
