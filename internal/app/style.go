package app

import (
	"context"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// The style of the shell and the layout of the notifications answer for each
// other while only one of them is chosen: a style decides a layout that
// follows it, and a layout chosen before there was a style decides the style,
// so an upgrade changes nobody's look. A chosen layout never follows and a
// chosen style is never derived, so the two cannot chase each other. Changing
// the layout changes the layout alone: keepStyle writes the derived style down
// first.

// layoutOfStyle is the notification layout that belongs to a style.
func layoutOfStyle(style string) string {
	if style == desktop.StylePlain {
		return notify.LayoutStacks
	}
	return notify.LayoutTalismans
}

// styleOfLayout is the style a chosen layout stands for, or "" for no choice.
func styleOfLayout(layout string) string {
	switch layout {
	case notify.LayoutStacks:
		return desktop.StylePlain
	case notify.LayoutTalismans:
		return desktop.StyleKaiki
	default:
		return ""
	}
}

// followedLayout is the layout a notification layout that is not chosen takes.
func followedLayout() string { return layoutOfStyle(buildDesktopService().ChosenStyle()) }

// styleInForce is the style the shell shows now.
func styleInForce() string {
	values, _ := buildDesktopService().Settings()
	return values.Style
}

// keepStyle writes the style in force into desktop.json when it names none,
// before a change of the notification layout would move it. A desktop.json that
// does not read is the user's to repair, and must not stop the notifications.
//
// Call it without the lock of notifications.json: both files are guarded by
// the lock on their directory, which this takes.
func keepStyle() error {
	svc := buildDesktopService()
	st := svc.Status()
	if st.FileError != "" || slices.Contains(st.Overridden, "style") {
		return nil
	}
	// A style touches neither hypridle nor the session, so there is nothing
	// for a context to cancel.
	return carrySettings("desktop.json", func() error {
		_, err := svc.Set(context.Background(), desktop.Patch{Style: &st.Values.Style}, nil)
		return err
	})
}

// derivedStyle is the style the chosen notification layout stands for, and
// notifications.json. A file that does not read derives nothing.
func derivedStyle() (style, file string) {
	path := notifySettingsPath()
	keys, err := readNotifySettings(path)
	if err != nil {
		return "", ""
	}
	return styleOfLayout(notify.ChosenLayout(keys)), path
}

// announceStyle tells the shell when a change of notifications.json moved the
// style, or the file it comes from. desktopMu keeps it from sending a status
// older than the one a `v1/desktop.set` has just sent.
func (d *daemonRuntime) announceStyle() {
	d.desktopMu.Lock()
	defer d.desktopMu.Unlock()
	st := desktopStatus(buildDesktopService().Status())
	if sent := styleKey(st); sent != d.styleSent {
		d.styleSent = sent
		d.publishEvent(protocol.TopicDesktop, "updated", st)
	}
}

func styleKey(st desktop.Status) string {
	return st.Values.Style + " " + st.Sources["style"].File
}
