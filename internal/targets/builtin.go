package targets

// OptInWrites says what an opt-in built-in target writes to; ok is false for
// every other name. Those targets stay off until targets.json switches them on:
// they reach into an app's own data (every Obsidian vault), write a theme the
// user must still load by hand or restart an app, so a fresh install does none
// of it unasked.
func OptInWrites(name string) (writes string, ok bool) {
	switch name {
	case "obsidian":
		return "writes .obsidian/snippets/kaiki.css and edits .obsidian/appearance.json in every Obsidian vault", true
	case "telegram":
		return "writes ~/.cache/kaiki/telegram/kaiki.tdesktop-theme", true
	case "chromium":
		return "writes ~/.cache/kaiki/chromium-theme/manifest.json", true
	case "learnharness":
		return "writes the plugin kaiki-font into ~/.config/LearnHarness/data/plugins", true
	case "telegram-restart":
		return "writes ~/.cache/kaiki/telegram/font and restarts a running Telegram when the theme's font changes", true
	default:
		return "", false
	}
}

// BuiltinOn reports whether the file leaves the built-in target name switched on.
func (f File) BuiltinOn(name string) bool {
	if on, set := f.Builtin[name]; set {
		return on
	}
	_, optIn := OptInWrites(name)
	return !optIn
}
