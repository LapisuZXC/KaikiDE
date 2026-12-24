package main

import (
	"context"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// putLoad repeats what the shell and the bar ask for, with a theme switch now
// and then.
func putLoad(ctx context.Context, sock string, d time.Duration) error {
	client, err := ipc.Dial(ctx, sock)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	var themes []struct {
		ID string `json:"id"`
	}
	if err := client.Call(ctx, protocol.MethodThemeList, nil, &themes); err != nil {
		return err
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	end := time.After(d)
	for i := 0; ; i++ {
		if err := oneRound(ctx, client, i, themes[i/20%len(themes)].ID); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-end:
			return nil
		case <-tick.C:
		}
	}
}

func oneRound(ctx context.Context, client *ipc.Client, i int, themeID string) error {
	methods := []string{
		protocol.MethodThemeCurrent, protocol.MethodNotifyState, protocol.MethodOverlayStatus,
		protocol.MethodPomodoroStatus, protocol.MethodCalendarMonth,
	}
	if i%5 == 0 {
		methods = append(methods, protocol.MethodThemeList, protocol.MethodKeybindsList)
	}
	for _, m := range methods {
		if err := client.Call(ctx, m, nil, nil); err != nil {
			return err
		}
	}
	if i%20 == 0 {
		return client.Call(ctx, protocol.MethodThemeSwitch, map[string]string{"target": themeID}, nil)
	}
	return nil
}
