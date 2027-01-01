package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/apps"
	"github.com/LapisuZXC/KaikiDE/internal/assets"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/lang"
	"github.com/LapisuZXC/KaikiDE/internal/launcher"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/platform/watch"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const (
	pomoActiveTickInterval = 1 * time.Second
	pomoIdleTickInterval   = 15 * time.Second
	reminderCheckInterval  = 20 * time.Second
	vaultWatchDebounce     = 250 * time.Millisecond
	daemonShutdownTimeout  = 5 * time.Second
	dbusNotifyTimeout      = 3 * time.Second
)

type daemonRuntime struct {
	srv       *ipc.Server
	themeSvc  *theme.Service
	assetsSvc *assets.Service
	// wallpaperCopyCh asks for copies of new wallpapers; it holds one request.
	wallpaperCopyCh chan struct{}
	animSvc         *anim.Service
	calSvc          *calendar.Service
	// calSettingsProblem is the calendar.json problem last logged.
	calSettingsProblem string
	menuSvc            *menu.Service
	appsSvc            *apps.Service // nil without Hyprland
	launcherSvc        *launcher.Service
	langSvc            *lang.Service
	overlayMgr         *overlay.Manager
	notifySvc          *notify.Service
	soundSvc           *sound.Service
	// soundLoad is held from reading the sound settings to putting them in
	// force, so an older read never replaces a newer one.
	soundLoad     sync.Mutex
	soundNews     soundNews
	hardware      Hardware
	deviceGate    *sound.DeviceGate
	notifyBus     notifyBusRelay
	notifySaveCh  chan struct{}
	system        systemWatch
	notifyBarMu   sync.Mutex
	notifyLastBar notify.BarStatus
	notices       *sessionNotifier
	stderr        io.Writer
	startedAt     time.Time
	metrics       *daemonMetrics // nil unless monitored
	parts         *daemonParts
	// servicesAsked has runPluginServices look again.
	servicesAsked chan struct{}
	// clipsStopped has runClipGuard look for recorders that come later.
	clipsStopped chan struct{}
	themeMu      sync.Mutex
	assetsMu     sync.Mutex
	animMu       sync.Mutex
	desktopMu    sync.Mutex
	// styleSent is the style the shell was last told, with the file it comes
	// from. desktopMu guards it.
	styleSent    string
	pomoWakeCh   chan struct{}
	watchResetCh chan struct{}

	// notifySettingsSent is what a client that read notifications.json's
	// settings at start, or followed the events since, holds.
	notifySettingsMu   sync.Mutex
	notifySettingsSent notify.Settings
	// notifyDNDLast is the Do Not Disturb value last written to the state dir.
	notifyDNDLast atomic.Bool
}

// RunDaemon runs the 24/7 kaikid daemon (IPC server, adaptive Pomodoro ticker, reminders, and fsnotify watcher).
// hw is where it hears about devices and power: HostHardware for the real machine.
func RunDaemon(ctx context.Context, args []string, stdout, stderr io.Writer, hw Hardware) int {
	// Several loops log at once; serialise writes so lines do not interleave.
	stderr = &lockedWriter{w: stderr}
	if handleDaemonMetaArgs(args, stdout) {
		return 0
	}
	sockPath, ok := parseDaemonFlags(args, stderr)
	if !ok {
		return 2
	}
	if sockPath == "" {
		var err error
		sockPath, err = ipc.SocketPath(os.Getenv("XDG_RUNTIME_DIR"))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "kaikid: %v\n", err)
			return 1
		}
	}
	migrateLayout(nil, stderr)
	return serveDaemon(ctx, sockPath, stderr, hw)
}

func handleDaemonMetaArgs(args []string, stdout io.Writer) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "version", "--version":
		_, _ = fmt.Fprintf(stdout, "kaikid %s\n", Version)
		return true
	case "help", "-h", "--help":
		_, _ = fmt.Fprintln(stdout, "kaikid — KaikiDE 24/7 background daemon (0% CGO)")
		_, _ = fmt.Fprintln(stdout, "Usage: kaikid [--socket=<path>] | kaikid version")
		return true
	default:
		return false
	}
}

func serveDaemon(ctx context.Context, sockPath string, stderr io.Writer, hw Hardware) int {
	sessionBus := dbus.SessionClient()
	defer func() { _ = sessionBus.Close() }()

	d := newDaemonRuntime(sockPath, sessionBus, stderr)
	// On every way out, also when kaikid is stopped while it starts: a client can
	// connect and play a sound before this goroutine sees that the socket is
	// ready. A player kaikid left behind would be cut off by whatever ends the
	// session next. Each one ends within the sound service's own time limit, so
	// this cannot hang.
	defer d.soundSvc.Wait()
	d.hardware = hw
	// Its quiet period starts here, with the daemon.
	d.deviceGate = sound.NewDeviceGate(hw.Now)
	d.metrics = newDaemonMetrics(d)
	// Before the socket opens: a part that is off then never answers.
	d.applyFeatures()
	d.registerHandlers()
	// Before the socket opens: a client that asks for the plugins then finds
	// the bar file already in line with them.
	d.syncPluginBar()

	serveErrCh := make(chan error, 1)
	go func() {
		serveErrCh <- d.srv.Serve(ctx)
	}()

	select {
	case <-d.srv.Ready():
	case err := <-serveErrCh:
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "kaikid: %v\n", err)
			return 1
		}
		return 0
	case <-ctx.Done():
		return shutdownDaemonServer(d.srv, serveErrCh, stderr)
	}

	// Images from a previous run belong to notifications that are gone. Not in
	// runNotifyServer: the history of a part switched off and on still has its own.
	// The socket is ours by now, so they are not those of a running kaikid.
	if dir := notifyImageDir(); dir != "" {
		_ = os.RemoveAll(dir)
	}

	loopCtx, cancelLoops := context.WithCancel(ctx)
	var bgWG sync.WaitGroup
	d.startLoops(loopCtx, &bgWG)

	var exitCode int
	select {
	case <-ctx.Done():
		cancelLoops()
		exitCode = shutdownDaemonServer(d.srv, serveErrCh, stderr)
	case err := <-serveErrCh:
		cancelLoops()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "kaikid: %v\n", err)
			exitCode = 1
		}
	}
	bgWG.Wait()
	// The socket and the bus name are gone by now, so this write has every
	// change a client or a sender made.
	d.saveNotifyHistory()
	d.flushTraces()
	return exitCode
}

// startLoops runs kaikid's background loops until ctx ends.
func (d *daemonRuntime) startLoops(ctx context.Context, wg *sync.WaitGroup) {
	ctx = d.metrics.trace(ctx)
	for _, loop := range []func(context.Context){
		d.runParts,
		d.runClipGuard,
		d.keepMovedThemes,
		d.renewLauncherRules,
		d.runNotifyHistory,
		d.runSettingsWatcher,
		d.runPluginServices,
		d.runSystemWatch,
		d.runRepairs,
		d.runDeviceWatch,
		d.runPowerWatch,
		d.runWineDPI,
		d.runWallpaperCopies,
		d.runMetrics,
		d.runTraceExport,
	} {
		wg.Go(func() { loop(ctx) })
	}
}

func shutdownDaemonServer(srv *ipc.Server, serveErrCh <-chan error, stderr io.Writer) int {
	shutCtx, cancel := context.WithTimeout(context.Background(), daemonShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaikid: shutdown: %v\n", err)
		return 1
	}
	if err := <-serveErrCh; err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(stderr, "kaikid: %v\n", err)
		return 1
	}
	return 0
}

// buildThemedOverlay starts the clock with the defaults of the theme in use.
func buildThemedOverlay(themeSvc *theme.Service) *overlay.Manager {
	mgr := buildOverlayManager()
	if id, err := themeSvc.CurrentID(); err == nil {
		if resolved, loadErr := themeSvc.Load(id); loadErr == nil {
			applyThemeClockDefaults(mgr, resolved)
		}
	}
	return mgr
}

func newDaemonRuntime(sockPath string, sessionBus *dbus.Client, stderr io.Writer) *daemonRuntime {
	notices := &sessionNotifier{client: sessionBus, log: stderr}
	themeSvc := buildThemeService()
	overlayMgr := buildThemedOverlay(themeSvc)
	hyprClient, _, _ := connectHyprFromEnv()
	var hyprMenu menu.HyprClient
	var appsSvc *apps.Service
	if hyprClient != nil {
		hyprMenu = hyprClient
		appsSvc = apps.New(hyprClient)
	}
	d := &daemonRuntime{
		srv:             ipc.NewServer(sockPath),
		themeSvc:        themeSvc,
		wallpaperCopyCh: make(chan struct{}, 1),
		servicesAsked:   make(chan struct{}, 1),
		clipsStopped:    make(chan struct{}, 1),
		assetsSvc:       buildAssetsService(),
		animSvc:         buildAnimService(),
		calSvc:          buildCalendarService(notices),
		menuSvc:         menu.NewService(menu.Deps{Runner: menuExecRunner{}, Hypr: hyprMenu, BindPlaces: readBindPlaces}),
		appsSvc:         appsSvc,
		launcherSvc:     newLauncherService(hyprClient),
		langSvc:         newLangService(hyprClient, sessionBus),
		overlayMgr:      overlayMgr,
		notices:         notices,
		stderr:          stderr,
		startedAt:       time.Now(),
		pomoWakeCh:      make(chan struct{}, 1),
		watchResetCh:    make(chan struct{}, 1),
		notifySaveCh:    make(chan struct{}, 1),
	}
	// kaikid is the notification daemon (ADR-0010): runNotifyServer takes the
	// bus name and plugs the server into the relay.
	store := notify.NewStore(nil)
	d.loadNotifyHistory(store)
	store.StartIDs(time.Now())
	// A file kaikid cannot follow answers a client with an error, and the
	// client keeps the defaults.
	d.notifySettingsSent = notify.DefaultSettings()
	if keys, err := readNotifySettings(notifySettingsPath()); err == nil {
		if st, err := notify.ParseSettings(keys); err == nil {
			d.notifySettingsSent = st
		}
	}
	dnd := d.loadNotifyDND()
	d.notifyDNDLast.Store(dnd)
	store.SetDND(dnd)
	d.soundSvc = d.newSoundService()
	d.reloadSoundSettings()
	d.notifySvc = notify.NewService(store, notify.ServiceDeps{
		Bus:        &d.notifyBus,
		Publisher:  notifyPublisher{d: d},
		Player:     notifySoundPlayer{svc: d.soundSvc},
		ImageDir:   notifyImageDir(),
		HoldPopups: func() bool { return d.holdPopups(hyprClient) },
	})
	d.reloadNotifyRules()
	d.system.announcer = syshealth.NewAnnouncer()
	d.system.report = syshealth.Report{Failed: []syshealth.Unit{}, Pacnew: []syshealth.Pacnew{}, Broken: []syshealth.Broken{}, Unanswered: []string{}}
	d.system.repairs = make(chan []string, 1)
	d.notifyBus.repair = func() { _ = d.requestRepair() } // nothing left to repair: a stale button
	d.parts = d.newParts()
	return d
}

func (d *daemonRuntime) runScheduler(ctx context.Context) {
	pomoTimer := time.NewTimer(d.nextPomoInterval())
	defer pomoTimer.Stop()
	remTicker := time.NewTicker(reminderCheckInterval)
	defer remTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-d.pomoWakeCh:
			resetTimer(pomoTimer, d.nextPomoInterval())
		case <-pomoTimer.C:
			d.handlePomodoroTick(ctx)
			pomoTimer.Reset(d.nextPomoInterval())
		case <-remTicker.C:
			d.handleReminders(ctx)
		}
	}
}

func (d *daemonRuntime) nextPomoInterval() time.Duration {
	if st, err := d.calSvc.PomodoroStatus(); err == nil && st.Status == "running" {
		return pomoActiveTickInterval
	}
	return pomoIdleTickInterval
}

func (d *daemonRuntime) runVaultWatcher(ctx context.Context) {
	// made is the folder already seen to: one that goes away after that was
	// moved or deleted by the user, who may be about to put another in its
	// place, so it is waited for and not made again.
	made := ""
	for {
		if ctx.Err() != nil {
			return
		}
		dir, err := d.calSvc.ActiveDailyDir()
		// ActiveDailyDir checks vault containment, blocks _private and symlinks via calendar.DailyFolderPath.
		if err != nil || (dir != made && ensureDir(dir) != nil) {
			if !waitForResetOrDelay(ctx, d.watchResetCh, 5*time.Second) {
				return
			}
			continue
		}
		back := dir == made
		made = dir
		if !d.watchSingleDir(ctx, dir, back) {
			return
		}
	}
}

// watchSingleDir follows dir until ctx ends (it then returns false), the vault
// changes or the folder goes away. back means it was followed before: its
// notes may all be different now, so clients are told to look again.
func (d *daemonRuntime) watchSingleDir(ctx context.Context, dir string, back bool) bool {
	w, err := watch.New([]string{dir}, vaultWatchDebounce)
	if err != nil {
		return waitForResetOrDelay(ctx, d.watchResetCh, 2*time.Second)
	}
	if back {
		d.publishEvent(protocol.TopicCalendar, "file_changed", map[string]string{"path": dir})
	}
	watchCtx, cancel := context.WithCancel(ctx)
	doneCh := make(chan struct{})
	go func() {
		defer close(doneCh)
		_ = w.Run(watchCtx, func(changedPath string) {
			if !isWatchableDailyNote(changedPath) {
				return
			}
			d.publishEvent(protocol.TopicCalendar, "file_changed", map[string]string{"path": changedPath})
		})
	}()

	select {
	case <-ctx.Done():
		cancel()
		<-doneCh
		return false
	case <-d.watchResetCh:
		cancel()
		<-doneCh
		return true
	case <-doneCh:
		cancel()
		return waitForResetOrDelay(ctx, d.watchResetCh, 2*time.Second)
	}
}

func (d *daemonRuntime) publishEvent(topic protocol.Topic, evType string, payload any) {
	_ = d.srv.Publish(topic, evType, payload)
}

// lockedWriter serialises writes to a writer shared by kaikid's loops.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
