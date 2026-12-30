package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// partWiring is what a part does inside kaikid; what it fills outside is in
// its feature.Part.
type partWiring struct {
	// loops run while the part is on.
	loops []func(context.Context)
	// back runs when the part comes on again, not when kaikid starts with it on.
	back func() error
	// off runs once the loops and the calls of the part have ended.
	off func() error
	// announce tells clients that follow the part's own topic.
	announce func(on bool)
	// away says what stands in for the part while it is off.
	away func() string
}

// partState is one part inside a running kaikid.
type partState struct {
	wiring partWiring
	// gate is held for reading by every call to the part, so switching it off
	// waits for them and none writes afterwards.
	gate sync.RWMutex
	// on changes under gate. It is atomic for those who may already be inside
	// a call to the part and must not take gate again.
	on atomic.Bool
	// settled says wiring.off has run since the part was last on.
	settled bool
	// problem is why the last switch did not do all of it; the next request
	// tries again.
	problem string
	// stop ends the loops and waits for them; nil while none run.
	stop func()
}

// daemonParts keeps the parts of kaikid in line with features.json.
type daemonParts struct {
	// mu serialises switches: the settings watcher and a client may both ask.
	mu    sync.Mutex
	parts map[feature.ID]*partState
	// loopCtx makes the context of a part's loops; nil until kaikid starts its
	// loops, and again once it is ending.
	loopCtx func() (context.Context, context.CancelFunc)
	// problem is why features.json could not be read. The last list that could
	// be is in force then.
	problem string
}

func (d *daemonRuntime) newParts() *daemonParts {
	wiring := map[feature.ID]partWiring{
		feature.Calendar: {
			loops:    []func(context.Context){d.runScheduler, d.runVaultWatcher},
			off:      d.pausePomodoro,
			announce: d.announcePomodoro,
		},
		feature.Clipboard: {back: d.startClips, off: d.stopClips},
		feature.AppsHub:   {announce: func(bool) { signalWaybar(waybarAppsSignal) }},
		feature.Notifications: {
			loops:    []func(context.Context){d.runNotifyServer},
			off:      d.closeNotifyHub,
			announce: func(bool) { signalWaybar(waybarNotifySignal) },
			away:     d.whoNotifies,
		},
	}
	p := &daemonParts{parts: map[feature.ID]*partState{}}
	for _, part := range feature.All() {
		state := &partState{wiring: wiring[part.ID]}
		state.on.Store(true)
		p.parts[part.ID] = state
	}
	return p
}

// featureView is a part with its state, as v1/features.list has it.
type featureView struct {
	feature.Part
	// Only their names: the shell has its own list of files and sizes
	// (shell/PartsCatalog.qml), which cannot name a file it lacks.
	Panels   []string `json:"panels"`
	Sections []string `json:"sections"`
	Enabled  bool     `json:"enabled"`
	// Problem is what the last switch could not do.
	Problem string `json:"problem,omitempty"`
	// Away says what stands in for a part that is off.
	Away string `json:"away,omitempty"`
}

func viewFeature(part feature.Part, enabled bool) featureView {
	return featureView{Part: part, Panels: part.PanelNames(), Sections: part.SectionIDs(), Enabled: enabled}
}

type featuresReply struct {
	Features []featureView `json:"features"`
	// Problem is why features.json cannot be read; the states are then the
	// ones in force, not the file's.
	Problem string `json:"problem,omitempty"`
}

type featureSetParams struct {
	ID      feature.ID `json:"id"`
	Enabled *bool      `json:"enabled"`
}

func featureStore() feature.Store {
	return feature.NewStore(kaikiDirs().Config, kaikiStateDir())
}

func (d *daemonRuntime) registerFeatureHandlers() {
	d.srv.Handle(protocol.MethodFeaturesList, func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
		d.parts.mu.Lock()
		res := d.parts.reply()
		d.parts.mu.Unlock()
		return d.parts.sayAway(res), nil
	})
	d.srv.Handle(protocol.MethodFeaturesSet, d.rpcFeaturesSet)
}

func (d *daemonRuntime) rpcFeaturesSet(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p featureSetParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if p.ID == "" || p.Enabled == nil {
		return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "id and enabled are required"}
	}
	res, err := d.setFeature(p.ID, *p.Enabled)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return d.parts.sayAway(res), nil
}

func (d *daemonRuntime) setFeature(id feature.ID, on bool) (featuresReply, error) {
	d.parts.mu.Lock()
	defer d.parts.mu.Unlock()
	if _, err := featureStore().Set(id, on); err != nil {
		return featuresReply{}, err
	}
	d.applyFeaturesLocked()
	return d.parts.reply(), nil
}

// handle registers a method. When a part owns it, the method answers only
// while the part is on.
func (d *daemonRuntime) handle(method string, h ipc.HandlerFunc) {
	part, owned := feature.ByMethod(method)
	if !owned {
		d.srv.Handle(method, h)
		return
	}
	state := d.parts.parts[part.ID]
	d.srv.Handle(method, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		state.gate.RLock()
		defer state.gate.RUnlock()
		if !state.on.Load() {
			return nil, mapDomainRPCError(partOffError(part))
		}
		return h(ctx, raw)
	})
}

// applyFeatures brings the parts in line with features.json.
func (d *daemonRuntime) applyFeatures() {
	d.parts.mu.Lock()
	defer d.parts.mu.Unlock()
	d.applyFeaturesLocked()
}

func (d *daemonRuntime) applyFeaturesLocked() {
	before := d.parts.problem
	store := featureStore()
	off, err := store.InForce()
	d.parts.problem = ""
	if err != nil {
		d.parts.problem = err.Error()
	} else {
		err = store.Remember(off)
	}
	changed := before != d.parts.problem
	if err != nil && (changed || d.parts.problem == "") {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: features: %v; the last choice that could be read stays in force\n", err)
	}
	for _, part := range feature.All() {
		state := d.parts.parts[part.ID]
		if d.switchPart(part.ID, state, !slices.Contains(off, part.ID)) {
			changed = true
		}
	}
	// Before the word goes out: a client that then reads the binds has the new
	// ones. Asked every time, as the file may have been switched without kaikid.
	if err := syncFeatureBinds(context.Background()); err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: features: keybinds: %v\n", err)
	}
	if changed {
		d.publishEvent(protocol.TopicFeatures, "changed", d.parts.reply())
	}
}

// switchPart reports whether clients have something new to hear about the part.
func (d *daemonRuntime) switchPart(id feature.ID, state *partState, on bool) bool {
	had := state.problem
	switched := state.set(on, d.parts.loopCtx)
	if switched && state.wiring.announce != nil {
		state.wiring.announce(on)
	}
	if had == state.problem {
		return switched
	}
	if state.problem != "" {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: features: %s: %s\n", id, state.problem)
	}
	return true
}

// set switches the part and reports whether it was the other way before. Its
// caller holds daemonParts.mu, the only place on is written.
func (s *partState) set(on bool, loopCtx func() (context.Context, context.CancelFunc)) bool {
	changed := s.on.Load() != on
	if changed {
		s.gate.Lock()
		s.on.Store(on)
		s.gate.Unlock()
	}
	if on {
		s.settled = false
		s.start(loopCtx)
		if (changed || s.problem != "") && s.wiring.back != nil {
			s.note(s.wiring.back())
		}
		return changed
	}
	if s.stop != nil {
		s.stop()
		s.stop = nil
	}
	if (!s.settled || s.problem != "") && s.wiring.off != nil {
		s.note(s.wiring.off())
	}
	s.settled = true
	return changed
}

func (s *partState) note(err error) {
	s.problem = ""
	if err != nil {
		s.problem = err.Error()
	}
}

func (s *partState) start(loopCtx func() (context.Context, context.CancelFunc)) {
	if s.stop != nil || loopCtx == nil {
		return
	}
	ctx, cancel := loopCtx()
	var wg sync.WaitGroup
	for _, loop := range s.wiring.loops {
		wg.Go(func() { loop(ctx) })
	}
	s.stop = func() {
		cancel()
		wg.Wait()
	}
}

// runParts runs the loops of the parts that are on until ctx ends. It returns
// once all of them have, whatever was switched in between.
func (d *daemonRuntime) runParts(ctx context.Context) {
	d.parts.mu.Lock()
	d.parts.loopCtx = func() (context.Context, context.CancelFunc) { return context.WithCancel(ctx) }
	d.applyFeaturesLocked()
	d.parts.mu.Unlock()

	<-ctx.Done()

	d.parts.mu.Lock()
	defer d.parts.mu.Unlock()
	d.parts.loopCtx = nil
	for _, state := range d.parts.parts {
		if state.stop != nil {
			state.stop()
			state.stop = nil
		}
	}
}

func (p *daemonParts) isOn(id feature.ID) bool { return p.parts[id].on.Load() }

func (p *daemonParts) reply() featuresReply {
	res := featuresReply{Features: []featureView{}, Problem: p.problem}
	for _, part := range feature.All() {
		state := p.parts[part.ID]
		view := viewFeature(part, state.on.Load())
		view.Problem = state.problem
		res.Features = append(res.Features, view)
	}
	return res
}

// sayAway adds what stands in for the parts that are off. It may ask another
// program, so its caller holds no lock.
func (p *daemonParts) sayAway(res featuresReply) featuresReply {
	for i, view := range res.Features {
		if away := p.parts[view.ID].wiring.away; away != nil && !view.Enabled {
			res.Features[i].Away = away()
		}
	}
	return res
}

// pausePomodoro stops the clock of a running timer: without the scheduler
// nothing would end it, and it would come back as long expired.
func (d *daemonRuntime) pausePomodoro() error {
	if _, err := d.calSvc.PomodoroPause(); err != nil {
		return fmt.Errorf("pause the timer: %w", err)
	}
	return nil
}

// announcePomodoro empties the bar cell when the calendar goes off and fills
// it when it is back: kaiki waybar pomodoro keeps running and only listens.
func (d *daemonRuntime) announcePomodoro(on bool) {
	if !on {
		d.publishEvent(protocol.TopicPomodoro, "off", offWaybarPayload())
		return
	}
	if st, err := d.calSvc.PomodoroStatus(); err == nil {
		d.publishEvent(protocol.TopicPomodoro, "on", pomodoroWaybarPayload(st))
	}
}
