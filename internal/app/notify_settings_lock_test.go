package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// `kaiki notify rule` and `layout` write notifications.json themselves while
// kaikid writes it for the hub. Each is a read-change-write of the whole
// file, so without one lock for every process the slower writer puts back
// what it read and the other's change is gone.
func TestNotifySettingsWritersInOtherProcessesLoseNothing(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := notifySettingsFile(sockPath)
	client, _ := notifySettingsDaemon(t, sockPath)

	const writers = 16
	var wg sync.WaitGroup
	failed := make(chan string, writers)
	for i := range writers {
		wg.Go(func() {
			if _, errOut, code := runNotifyCLI(t, "rule", fmt.Sprintf("app%d", i), "mute"); code != 0 {
				failed <- errOut
			}
		})
	}
	for i := range writers {
		mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"popup": map[string]any{"low_ms": 2000 + i}}, nil)
	}
	wg.Wait()
	close(failed)
	for errOut := range failed {
		t.Errorf("kaiki notify rule: %s", errOut)
	}

	keys := readSettingsMap(t, path)
	rules, err := notify.ParseRules(keys["rules"])
	if err != nil {
		t.Fatal(err)
	}
	for i := range writers {
		if !rules[fmt.Sprintf("app%d", i)].Mute {
			t.Errorf("the rule of app%d was lost to a concurrent write", i)
		}
	}
	if st, err := notify.ParseSettings(keys); err != nil || st.Popup.LowMS != 2015 {
		t.Errorf("popup.low_ms = %d (%v), want the last patch, 2015", st.Popup.LowMS, err)
	}
	// The lock is not a file left beside the settings.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), "lock") {
			t.Errorf("a lock file %s is left in the config directory", e.Name())
		}
	}
}
