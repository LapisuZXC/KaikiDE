package lang

// Module is one line of Waybar's custom-module JSON.
type Module struct {
	Text    string `json:"text"`
	Alt     string `json:"alt,omitempty"`
	Tooltip string `json:"tooltip,omitempty"`
	Class   string `json:"class,omitempty"`
}

// WaybarModule renders the active entry as the language button. The class is the
// source, so a theme can tell an fcitx5 engine from a plain layout.
func WaybarModule(st State) Module {
	cur, ok := st.Current()
	if !ok {
		return Module{Text: "--", Tooltip: "No input source: Hyprland and fcitx5 did not answer", Class: "unavailable"}
	}
	return Module{
		Text:    cur.Label,
		Alt:     cur.ID,
		Tooltip: cur.Name + "\nClick: choose · Scroll: switch",
		Class:   st.Source,
	}
}
