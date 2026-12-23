package sound

import (
	"errors"
	"fmt"
	"strconv"
)

// ErrNoPlayer is a machine with neither player installed.
var ErrNoPlayer = errors.New("neither pw-play nor paplay is installed")

// paVolumeNorm is PulseAudio's 100%.
const paVolumeNorm = 65536

// PlayerCommand returns the command that plays file at volume (0 to 100):
// PipeWire's pw-play, else paplay. lookPath is exec.LookPath.
//
// The stream is marked as a notification, so a session manager's role
// policy can treat it as an event sound rather than music. The file comes
// from a settings file or a theme directory, so "--" ends the options: no
// path is ever read as one.
func PlayerCommand(lookPath func(string) (string, error), file string, volume int) ([]string, error) {
	volume = min(max(volume, 0), 100)
	if bin, err := lookPath("pw-play"); err == nil {
		return []string{bin, "--volume=" + strconv.FormatFloat(float64(volume)/100, 'f', 2, 64), "--media-role=Notification", "--", file}, nil
	}
	if bin, err := lookPath("paplay"); err == nil {
		return []string{bin, fmt.Sprintf("--volume=%d", volume*paVolumeNorm/100), "--property=media.role=event", "--", file}, nil
	}
	return nil, ErrNoPlayer
}
