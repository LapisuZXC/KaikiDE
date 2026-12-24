package app

import (
	"context"
	"fmt"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/lang"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// runWaybarLang streams the language button, printing a line only on change.
func runWaybarLang(ctx context.Context, stdout, stderr io.Writer) int {
	hypr, _, _ := connectHyprFromEnv()
	bus, err := dbus.ConnectSession()
	if err != nil {
		bus = nil
	}
	defer func() { _ = bus.Close() }()

	from := lang.Announcers{Methods: bus.WatchFcitx, MethodsHeard: bus.HasTray}
	if hypr != nil {
		from.Layouts = hypr.WatchLayouts
	}
	var last lang.Module
	first := true
	err = newLangService(hypr, bus).Watch(ctx, from, func(st lang.State, err error) error {
		if err != nil && first {
			_, _ = fmt.Fprintf(stderr, "kaiki waybar lang: %v\n", err)
		}
		m := lang.WaybarModule(st)
		if !first && m == last {
			return nil
		}
		first, last = false, m
		return writeJSONLine(stdout, m)
	})
	if err != nil {
		return exitOnStop(ctx, err)
	}
	return 0
}

func exitOnStop(ctx context.Context, err error) int {
	if isWaybarStopErr(ctx, err) {
		return 0
	}
	return 1
}
