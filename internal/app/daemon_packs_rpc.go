package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// packParams name a recorded pack and what to do with it. There is no path among
// them, and none is read.
type packParams struct {
	Name   string `json:"name"`
	Action string `json:"action"`
	// Plan is the hash v1/packs.plan gave.
	Plan string `json:"plan"`
}

// packResult answers a plan, a run and, as the data of its error, a run that
// failed halfway.
type packResult struct {
	Name   string `json:"name"`
	Action string `json:"action"`
	Plan   string `json:"plan,omitempty"`
	// Report is the deploy.SwitchReport or deploy.RemoveReport that the kaiki
	// pack command gives with --json, with home as ~.
	Report any `json:"report"`
}

// packPlan is a plan with what does it, if it is still the plan then.
type packPlan struct {
	report any
	hash   string
	run    func(ctx context.Context) (any, error)
}

func (d *daemonRuntime) registerPacksHandlers() {
	d.srv.Handle(protocol.MethodPacksChanged, func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		d.publishPacksChanged(ctx)
		return struct{}{}, nil
	})
	d.srv.Handle(protocol.MethodPacksGet, func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
		packs, err := buildDeployService().InstalledPacks()
		if err != nil {
			return nil, packRPCError(err)
		}
		return map[string]any{"packs": shortPaths(packs)}, nil
	})
	d.srv.Handle(protocol.MethodPacksPlan, d.rpcPacksPlan)
	d.srv.Handle(protocol.MethodPacksRun, d.rpcPacksRun)
}

func (d *daemonRuntime) publishPacksChanged(context.Context) {
	d.publishEvent(protocol.TopicPacks, "changed", nil)
	select {
	case d.servicesAsked <- struct{}{}:
	default:
	}
}

func (d *daemonRuntime) rpcPacksPlan(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	p, rpcErr := decodePackParams(raw)
	if rpcErr != nil {
		return nil, rpcErr
	}
	plan, err := d.planPack(ctx, p)
	if err != nil {
		return nil, packRPCError(err)
	}
	return packResult{Name: p.Name, Action: p.Action, Plan: plan.hash, Report: shortPaths(plan.report)}, nil
}

// rpcPacksRun does what was planned. The client may be gone before it is done, a
// closed hub or a shell that crashed: that must not leave a pack half switched.
func (d *daemonRuntime) rpcPacksRun(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	p, rpcErr := decodePackParams(raw)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.Plan == "" {
		return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "plan is required: the hash v1/packs.plan gave"}
	}
	ctx = context.WithoutCancel(ctx)
	plan, err := d.planPack(ctx, p)
	switch {
	case errors.Is(err, deploy.ErrPackNotInstalled):
		return nil, packRPCError(err)
	case err != nil:
		return nil, packRPCError(errors.Join(deploy.ErrPlanChanged, err))
	case plan.hash != p.Plan:
		return nil, packRPCError(deploy.ErrPlanChanged)
	}
	rep, err := plan.run(ctx)
	res := packResult{Name: p.Name, Action: p.Action, Report: shortPaths(rep)}
	if err == nil {
		return res, nil
	}
	rpcErr = packRPCError(err)
	if rpcErr.Code == protocol.CodeInternalError {
		rpcErr.Data, _ = json.Marshal(res)
	}
	return nil, rpcErr
}

func decodePackParams(raw json.RawMessage) (packParams, *protocol.RPCError) {
	var p packParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return p, rpcErr
	}
	if p.Name == "" {
		return p, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "name is required: a pack of v1/packs.get"}
	}
	switch p.Action {
	case "enable", "disable", "remove":
		return p, nil
	}
	return p, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "action is enable, disable or remove"}
}

func (d *daemonRuntime) planPack(ctx context.Context, p packParams) (packPlan, error) {
	svc := buildDeployService()
	if p.Action == "remove" {
		show, made, err := planPackRemoval(ctx, svc, p.Name)
		return newPackPlan(p, show, func(ctx context.Context) (any, error) {
			hold := d.holdTheme(func() bool {
				// The run may have waited long since the plan was made.
				notes := slices.Clone(made.Notes)
				noteActiveTheme(made.Actions, &notes, activeThemeID())
				return slices.Equal(notes, show.Notes)
			})
			return removePack(ctx, svc, deploy.RemoveOptions{Name: p.Name, Shown: &made, Hold: hold}, d.stderr, d.publishPacksChanged)
		}), err
	}
	opts := deploy.SwitchOptions{Name: p.Name, On: p.Action == "enable", DryRun: true}
	made, err := svc.SwitchPack(ctx, opts)
	return newPackPlan(p, made, func(ctx context.Context) (any, error) {
		opts.DryRun, opts.Shown, opts.Hold = false, &made, d.holdTheme(nil)
		return switchPack(ctx, svc, opts, d.stderr, d.publishPacksChanged)
	}), err
}

// holdTheme keeps theme switches, which read the themes and templates of packs,
// from seeing half of a run. The order is the lock of the packs, then themeMu:
// nothing that holds themeMu may wait for the packs. `still` says, with the theme
// held, whether the plan is good yet.
func (d *daemonRuntime) holdTheme(still func() bool) deploy.Hold {
	return func() (func(), error) {
		d.themeMu.Lock()
		if still != nil && !still() {
			d.themeMu.Unlock()
			return nil, deploy.ErrPlanChanged
		}
		return d.themeMu.Unlock, nil
	}
}

func newPackPlan(p packParams, report any, run func(context.Context) (any, error)) packPlan {
	raw, _ := json.Marshal(report) // plain strings, numbers and lists
	sum := sha256.Sum256(append([]byte(p.Action+"\n"), raw...))
	return packPlan{report: report, hash: hex.EncodeToString(sum[:]), run: run}
}

func packRPCError(err error) *protocol.RPCError {
	code := protocol.CodeInternalError
	switch {
	case errors.Is(err, deploy.ErrPlanChanged):
		code = protocol.CodePlanChanged
	case errors.Is(err, deploy.ErrPackNotInstalled):
		code = protocol.CodeNotFound
	case errors.Is(err, deploy.ErrBusy):
		code = protocol.CodeUnavailable
	case errorsIsAny(err, deploy.ErrRemovalPending, deploy.ErrSwitchPending, deploy.ErrInTheWay):
		code = protocol.CodeValidationFailed
	}
	message, _ := shortPaths(err.Error()).(string)
	return &protocol.RPCError{Code: code, Message: message}
}

// shortPaths is v as JSON has it, with the home directory as ~ in every text.
func shortPaths(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var plain any
	if json.Unmarshal(raw, &plain) != nil {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" || home == "/" {
		return plain
	}
	// Not the end of a longer path, /mnt/home/user.
	return mapTexts(plain, regexp.MustCompile(`(^|[^\w/.-])`+regexp.QuoteMeta(home)+`(/|$)`))
}

func mapTexts(v any, home *regexp.Regexp) any {
	switch v := v.(type) {
	case string:
		return home.ReplaceAllString(v, "${1}~${2}")
	case []any:
		for i := range v {
			v[i] = mapTexts(v[i], home)
		}
	case map[string]any:
		for key := range v {
			v[key] = mapTexts(v[key], home)
		}
	}
	return v
}
