package deploy

// corePackages are the packages KaikiDE itself depends on or can use, as
// packaging/PKGBUILD has them (a test compares the two). A removed pack may have
// brought one of these too, and it must not be offered for removal.
func corePackages() []string {
	return []string{
		"hyprland", "uwsm", "hyprlock", "hypridle", "quickshell", "waybar",
		"rofi", "libnotify", "awww", "kitty", "htop", "neovim", "firefox",
		"thunar", "wl-clipboard", "grim", "slurp", "cliphist", "wireplumber",
		"brightnessctl", "starship", "bash", "git", "qt6ct", "qt5ct",
		"adw-gtk-theme", "papirus-icon-theme", "ttf-jetbrains-mono-nerd", "noto-fonts", "noto-fonts-emoji", "ttf-nerd-fonts-symbols",
		"noto-fonts-cjk", "sddm", "qt6-imageformats", "networkmanager", "bibata-cursor-theme", "cmake",
		"tmux", "fastfetch", "zsh-autosuggestions", "zsh-syntax-highlighting", "zathura", "swayimg", "mpv", "fuzzel",
		"pavucontrol", "sound-theme-freedesktop", "pipewire", "upower", "mission-center",
		"wine", "wine-mono", "wine-gecko", "winetricks", "gamescope",
	}
}
