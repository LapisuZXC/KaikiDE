package notify

import (
	"math"
	"time"
)

// idEpoch is what the ids count seconds from, 2026-01-01 UTC: late enough that
// they stay short to type and fit the shell's signed 32-bit integers for
// decades.
const idEpoch = 1767225600

// StartIDs moves the id counter to the seconds since idEpoch. An app may keep
// an id across a kaikid restart, and would then replace or close whatever got
// the same id since. A later start begins higher than an earlier one got to
// (nothing sends a notification a second for its whole run), so no counter
// has to be kept on disk, where `"history": false` wants nothing kept.
func (s *Store) StartIDs(now time.Time) {
	sec := now.Unix() - idEpoch
	if sec <= 0 || sec > math.MaxInt32 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID = max(s.nextID, uint32(sec))
}
