package app_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// fakeUserSystemd is a user manager made of one file per unit, <dir>/<unit>
// with its state and its environment, and a log of what was asked of it.
type fakeUserSystemd struct {
	t   *testing.T
	dir string
}

func newFakeUserSystemd(t *testing.T) fakeUserSystemd {
	t.Helper()
	bin, dir := t.TempDir(), t.TempDir()
	const fakeRun = `#!/bin/sh
cd "$UNITS" || exit 1
env= unit=
echo "run $*" >> log
while [ "$1" != -- ]; do
  case "$1" in
    --unit=*) unit=${1#*=} ;;
    --setenv=*) env="$env ${1#--setenv=}" ;;
  esac
  shift
done
[ -e "$unit" ] && exit 1
printf 'ActiveState=active\nEnvironment=%s\n' "${env# }" > "$unit.new" && mv "$unit.new" "$unit"
`
	const fakeCtl = `#!/bin/sh
cd "$UNITS" || exit 1
for unit; do :; done
case "$*" in
  *" show "*)
    for f in kaiki-plugin-*.service; do
      [ -e "$f" ] && { echo "Id=$f"; cat "$f"; echo; }
    done; exit 0 ;;
  *" stop "*) echo "stop $unit" >> log; [ -e "$unit" ] || exit 5; 
    # A failed unit stays loaded until reset-failed.
    grep -q =failed "$unit" || rm "$unit" ;;
  *" reset-failed "*) if grep -q =failed "$unit" 2>/dev/null; then rm "$unit"; fi ;;
esac
`
	for name, script := range map[string]string{"systemd-run": fakeRun, "systemctl": fakeCtl} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable.
			t.Fatal(err)
		}
	}
	t.Setenv("UNITS", dir)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	return fakeUserSystemd{t: t, dir: dir}
}

func (f fakeUserSystemd) read(name string) string {
	raw, _ := os.ReadFile(filepath.Join(f.dir, name)) //nolint:gosec // G304: the test's own folder.
	return string(raw)
}

func (f fakeUserSystemd) wait(what string, ok func() bool) {
	f.t.Helper()
	eventually(f.t, what+"; log:\n"+f.read("log"), ok)
}

func (f fakeUserSystemd) count(line string) int {
	return strings.Count("\n"+f.read("log"), "\n"+line)
}

const (
	syncUnit     = "kaiki-plugin-sync.service"
	syncManifest = `{"api": 2, "name": "Sync", "service": {"run": ["sync-notes", "$HOME", "a b"], "memory": 64},
 "settings": [{"key": "deck", "type": "text", "title": "Deck", "default": "Mining"}]}`
)

func writeSyncPlugin(t *testing.T, cfg, manifest string) {
	t.Helper()
	mustWriteAppFile(t, filepath.Join(cfg, "plugins", "sync", "plugin.json"), manifest)
}

func TestDaemonRunsThePluginsServices(t *testing.T) {
	sd := newFakeUserSystemd(t)
	client, cfg := settingsDaemon(t)
	up := func() bool { return sd.read(syncUnit) != "" }
	// The hub shows what a plugin runs where the user switches it on.
	named := func() string {
		var list struct {
			Plugins []struct {
				Programs []string `json:"programs"`
			} `json:"plugins"`
		}
		mustCall(t, client, protocol.MethodPluginsList, nil, &list)
		if len(list.Plugins) != 1 {
			return ""
		}
		return strings.Join(list.Plugins[0].Programs, "\n")
	}

	// Installed while kaikid runs, into a folder that was not there.
	writeSyncPlugin(t, cfg, syncManifest)
	sd.wait("the service", up)
	if got := named(); got != `service, up to 64 MiB of memory, running: sync-notes "$HOME" "a b"` {
		t.Errorf("programs = %q", got)
	}
	for _, want := range []string{"--property=MemoryMax=64M", "--property=StartLimitBurst=5", "--property=PartOf=graphical-session.target", "--expand-environment=no -- sync-notes $HOME a b", `{"deck":"Mining"}`} {
		if !strings.Contains(sd.read("log"), want) {
			t.Errorf("no %q in:\n%s", want, sd.read("log"))
		}
	}

	mustCall(t, client, protocol.MethodPluginsSet, map[string]any{"name": "sync", "values": map[string]any{"deck": "Words"}}, nil)
	sd.wait("the new setting", func() bool { return strings.Contains(sd.read(syncUnit), `"Words"`) })

	// Halfway through a save the manifest is no plugin. What runs goes on.
	stops := sd.count("stop ")
	writeSyncPlugin(t, cfg, "{")
	time.Sleep(600 * time.Millisecond) // Longer than the watch waits: nothing is to happen.
	if !up() || sd.count("stop ") != stops {
		t.Errorf("a half-written manifest ended the service:\n%s", sd.read("log"))
	}
	writeSyncPlugin(t, cfg, syncManifest)

	mustCall(t, client, protocol.MethodPluginsSet, map[string]any{"name": "sync", "enabled": false}, nil)
	sd.wait("the end of it when off", func() bool { return !up() })
	mustCall(t, client, protocol.MethodPluginsSet, map[string]any{"name": "sync", "enabled": true}, nil)
	sd.wait("it to be back", up)

	if err := os.RemoveAll(filepath.Join(cfg, "plugins")); err != nil {
		t.Fatal(err)
	}
	sd.wait("the end of it when gone", func() bool { return !up() })
}

// A restart of kaikid leaves what runs alone and gives what failed another try.
func TestDaemonStartFindsTheServices(t *testing.T) {
	sd := newFakeUserSystemd(t)
	sock := setupTestDaemonSocket(t)
	cfg := filepath.Join(filepath.Dir(filepath.Dir(sock)), "config", "kaiki")
	writeSyncPlugin(t, cfg, syncManifest)
	// Of a kaiki with another home, which has the same systemd.
	const other = "ActiveState=active\nEnvironment=KAIKI_PLUGIN_UNIT=0123456789ab-0123456789ab\n"
	mustWriteAppFile(t, filepath.Join(sd.dir, "kaiki-plugin-other.service"), other)

	run := func(until func() bool) {
		t.Helper()
		cancel, done := startTestDaemon(t, sock)
		sd.wait("the services", until)
		cancel()
		<-done
	}
	run(func() bool { return sd.read(syncUnit) != "" })
	started := sd.read(syncUnit)

	mustWriteAppFile(t, filepath.Join(sd.dir, syncUnit), strings.Replace(started, "=active", "=failed", 1))
	run(func() bool { return strings.Contains(sd.read(syncUnit), "=active") })
	run(func() bool { return true })
	if sd.count("run ") != 2 || sd.count("stop ") != 1 {
		t.Errorf("a new kaikid touched what runs:\n%s", sd.read("log"))
	}
	// Left over from the session before: its program talks to a dead compositor.
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "next")
	run(func() bool { return strings.Contains(sd.read(syncUnit), "HYPRLAND_INSTANCE_SIGNATURE=next") })
	if sd.read("kaiki-plugin-other.service") != other {
		t.Error("the service of another home is gone")
	}
}

// Without kaikid nothing is started, and what is switched off still ends.
func TestCommandsEndServicesWithoutKaikid(t *testing.T) {
	sd := newFakeUserSystemd(t)
	sock := setupTestDaemonSocket(t)
	t.Setenv("HOME", filepath.Dir(filepath.Dir(sock)))
	pack := appPack(t, "one", map[string]string{"plugins/sync/plugin.json": syncManifest, "config/sync/run.sh": "one"})
	runKaiki(t, "pack", "apply", "--yes", pack)
	if sd.count("run ") != 0 {
		t.Fatalf("started without a session:\n%s", sd.read("log"))
	}
	cancel, done := startTestDaemon(t, sock)
	sd.wait("the service", func() bool { return sd.read(syncUnit) != "" })
	// A new script with the manifest it had: the program has to be started again.
	mustWriteAppFile(t, filepath.Join(pack, "config", "sync", "run.sh"), "two")
	runKaiki(t, "pack", "apply", "--yes", pack)
	sd.wait("the restart", func() bool { return sd.count("run ") == 2 && sd.read(syncUnit) != "" })
	cancel()
	<-done

	runKaiki(t, "pack", "remove", "--yes", "one")
	if sd.read(syncUnit) != "" {
		t.Errorf("still there after the removal:\n%s", sd.read("log"))
	}
}

func TestPlanAndListNameTheService(t *testing.T) {
	newFakeUserSystemd(t)
	t.Setenv("HOME", filepath.Dir(filepath.Dir(setupTestDaemonSocket(t))))
	pack := appPack(t, "one", map[string]string{"plugins/sync/plugin.json": syncManifest})
	const program = `service, up to 64 MiB of memory, running: sync-notes "\$HOME" "a b"`
	plan := runKaiki(t, "pack", "apply", "--dry-run", pack)
	if !regexp.MustCompile(`adds a `+program).MatchString(plan) || !strings.Contains(plan, "from now on and in every session") {
		t.Errorf("plan:\n%s", plan)
	}
	runKaiki(t, "pack", "apply", "--yes", pack)
	if list := runKaiki(t, "plugin", "list"); !regexp.MustCompile(program + ` \(systemctl --user status ` + syncUnit).MatchString(list) {
		t.Errorf("list:\n%s", list)
	}
}
