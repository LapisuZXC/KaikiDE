package app

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/lang"
)

// waybarLangPoll is how often the language button re-reads both sources. Neither
// fcitx5 nor Hyprland's request socket announces an input-method switch made by a
// hotkey, so the module polls; each read is a handful of local socket calls.
const waybarLangPoll = 400 * time.Millisecond

// runWaybarLang streams the language button, printing a line only on change.
func runWaybarLang(ctx context.Context, stdout, stderr io.Writer) int {
	svc, closeSvc := buildLangService()
	defer closeSvc()

	ticker := time.NewTicker(waybarLangPoll)
	defer ticker.Stop()
	var last lang.Module
	first := true
	for {
		st, err := svc.State(ctx)
		if err != nil && first {
			_, _ = fmt.Fprintf(stderr, "kaiki waybar lang: %v\n", err)
		}
		if m := lang.WaybarModule(st); first || m != last {
			if err := writeJSONLine(stdout, m); err != nil {
				return exitOnStop(ctx, err)
			}
			first, last = false, m
		}
		select {
		case <-ctx.Done():
			return 0
		case <-ticker.C:
		}
	}
}

func exitOnStop(ctx context.Context, err error) int {
	if isWaybarStopErr(ctx, err) {
		return 0
	}
	return 1
}
