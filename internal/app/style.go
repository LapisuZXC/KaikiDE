package app

import (
	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// The style of the shell and the layout of the notifications answer for each
// other while only one of them is chosen: a style decides a layout that
// follows it, and a layout chosen before there was a style decides the style,
// so an upgrade changes nobody's look. A chosen layout never follows and a
// chosen style is never derived, so the two cannot chase each other.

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
