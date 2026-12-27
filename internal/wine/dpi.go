package wine

import (
	"context"
	"math"
	"strconv"
)

// standardDPI is what a new prefix has: scale 1.
const standardDPI = 96

// MatchDPI makes Windows programs as large as the rest of a desktop with this
// monitor scale; neither display driver of Wine does so by itself. It reports
// whether it changed the value. A value the user set is left alone, and so is a
// prefix that KaikiDE did not create.
func (s *Service) MatchDPI(ctx context.Context, scale float64) (bool, error) {
	if s.state() != StateReady || scale <= 0 {
		return false, nil
	}
	m := s.marker()
	_, have := s.settings()
	if have == 0 {
		have = standardDPI
	}
	want := int(math.Round(standardDPI * scale))
	if have == want {
		return false, s.rememberDPI(m, want)
	}
	if m.DPI == 0 {
		m.DPI = standardDPI
	}
	if have != m.DPI {
		return false, nil // the user's own value
	}
	if err := s.setDPI(ctx, want); err != nil {
		return false, err
	}
	return true, s.rememberDPI(m, want)
}

func (s *Service) rememberDPI(m marker, dpi int) error {
	if m.DPI == dpi {
		return nil
	}
	m.DPI = dpi
	return s.mark(m)
}

func (s *Service) setDPI(ctx context.Context, dpi int) error {
	steps := []Step{s.wine("Set the DPI",
		"wine", "reg", "add", `HKCU\Control Panel\Desktop`, "/v", "LogPixels", "/t", "REG_DWORD", "/d", strconv.Itoa(dpi), "/f")}
	// Waiting would last as long as an open program does.
	if !s.running(ctx) {
		steps = append(steps, s.saveStep())
	}
	_, err := s.apply(ctx, Report{Steps: steps})
	return err
}
