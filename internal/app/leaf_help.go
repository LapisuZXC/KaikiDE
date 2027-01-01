package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

// leafUsages are the usage lines of the subcommands whose command prints only
// their names in its own help. A subcommand prints its line on bad arguments too.
func leafUsages() map[string]string {
	return map[string]string{
		"anim apply":             "Usage: kaiki anim [--json] apply [--dry-run] [--quiet]",
		"anim build-hyprimate":   "Usage: kaiki anim [--json] build-hyprimate [--force] [--jobs=<N>] [--ref=<commit>]",
		"anim rebuild-hyprimate": "Usage: kaiki anim [--json] rebuild-hyprimate [--force] [--jobs=<N>] [--ref=<commit>]",
		"anim set":               "Usage: kaiki anim [--json] set [--engine=...] [--style=...] [--intensity=...] [--speed=...] [--drag=true|false] [--blur=true|false] [--no-apply] [--dry-run]",
		"anim status":            "Usage: kaiki anim [--json] status",
		"assets import":          "Usage: kaiki assets [--json] import [--min-width=1920] [--min-height=1080] <theme-id> <file-path>",
		"assets list":            "Usage: kaiki assets [--json] list <theme-id>",
		"deploy apply":           "Usage: kaiki deploy [--json] apply [--profile=base] [--dry-run] [--yes] [--with-shell[=bash,zsh,fish]] [--with-autostart] [--skip-omb] [--skip-systemd]",
		"deploy rollback":        "Usage: kaiki deploy [--json] rollback [--snapshot=id | --all [--yes]] [--dry-run]",
		"deploy status":          "Usage: kaiki deploy [--json] status",
		"diag asset-check":       "Usage: kaiki diag [--json] asset-check [--min-width=1920] [--min-height=1080] <dir>",
		"diag health":            "Usage: kaiki diag [--json] health",
		"diag hypr":              "Usage: kaiki diag [--json] hypr [state|monitors|clients|layers|binds|errors|version]",
		"diag logs":              "Usage: kaiki diag [--json] logs <hypr|portal|waybar|swaync|fcitx5|kaikid> [lines]",
		"diag mimes":             "Usage: kaiki diag [--json] mimes",
		"diag reload":            "Usage: kaiki diag [--json] reload [hypr|waybar|swaync|all]",
		"diag sample":            "Usage: kaiki diag [--json] sample <image> <x,y> [x2,y2 ...]",
		"diag shot":              "Usage: kaiki diag [--json] shot <screen|window|layer> [target] <out.png>",
		"diag validate":          "Usage: kaiki diag [--json] validate",
		"overlay clock":          "Usage: kaiki overlay [--json] clock [--dry-run] [--enabled=true|false] [--style=...] [--position=...] [--size=S|M|L]",
		"overlay status":         "Usage: kaiki overlay [--json] status",
		"overlay toggle":         "Usage: kaiki overlay [--json] toggle clock",
		"pack apply":             "Usage: kaiki pack [--json] apply [--dry-run] [--yes] [--only=themes,wm,apps,packages,config,plugins] [--pack=NAME] [--replace-config=DIR[,DIR]] [--replace-edited=all|FILE[,FILE]] [--take-over] <dir|archive.tar.gz|git-url>",
		"pack disable":           "Usage: kaiki pack [--json] disable [--dry-run] [--yes] <name>\n<name> is the one kaiki pack list shows.",
		"pack enable":            "Usage: kaiki pack [--json] enable [--dry-run] [--yes] <name>\n<name> is the one kaiki pack list shows.",
		"pack export":            "Usage: kaiki pack [--json] export [--only=themes,wm,apps,packages,plugins] [--name=NAME] [--desc=DESC] <dir|out.tar.gz>",
		"pack list":              "Usage: kaiki pack [--json] list [<dir|archive.tar.gz|git-url>]",
		"pack remove":            "Usage: kaiki pack [--json] remove [--dry-run] [--yes] <name>\n<name> is the one kaiki pack list shows.",
		"theme current":          "Usage: kaiki theme [--json] current",
		"theme delete":           "Usage: kaiki theme [--json] delete <theme-id> [--dry-run] [--yes] [--no-backup] [--keep-wallpapers]",
		"theme export":           "Usage: kaiki theme [--json] export [theme-id] [out.tar.gz] [--raw]",
		"theme fonts delete":     "Usage: kaiki theme [--json] fonts delete <filename>",
		"theme fonts import":     "Usage: kaiki theme [--json] fonts import <font-file> [font-file...]",
		"theme fonts list":       "Usage: kaiki theme [--json] fonts list",
		"theme fonts set":        "Usage: kaiki theme [--json] fonts set [--theme=<id>] [--ui=<family>] [--mono=<family>] [--cjk=<family>] [--size=<n>] [--reset]",
		"theme import":           "Usage: kaiki theme [--json] import <archive|dir|git-url> [--force|--keep] [--as=<new-id>] [--dry-run]",
		"theme list":             "Usage: kaiki theme [--json] list",
		"theme switch":           "Usage: kaiki theme [--json] switch [theme-id|next|prev] [--dry-run] [--no-notify]",
		"theme validate":         "Usage: kaiki theme [--json] validate [theme-id]",
		"theme wallpaper":        "Usage: kaiki theme [--json] wallpaper [next|prev] [--no-notify]",
	}
}

func leafUsage(leaf string) string { return leafUsages()[leaf] }

func hasLeafUsages(cmd string) bool {
	for leaf := range leafUsages() {
		if strings.HasPrefix(leaf, cmd+" ") {
			return true
		}
	}
	return false
}

// flagSetLeaves parse their flags with package flag, which stops at --help and
// describes every flag before anything runs.
func flagSetLeaves() []string {
	return []string{
		"anim apply", "anim set", "anim build-hyprimate", "anim rebuild-hyprimate",
		"overlay clock", "deploy apply", "deploy rollback",
		"pack export", "pack apply", "pack remove", "pack enable", "pack disable",
		"assets import", "diag asset-check",
	}
}

// answerLeafHelp answers `kaiki <command> <subcommand> --help`. Subcommands
// parse their arguments in several ways, and some would take --help for a name
// or a file, so it is answered here, before any of them runs: with the
// subcommand's own line and flags, or with the help of its command.
func answerLeafHelp(ctx context.Context, cmd string, args []string, run cliHandler, stdout io.Writer) bool {
	_, args = peelJSONFlag(args)
	if len(args) < 2 || !wantsHelp(args[1:]) {
		return false
	}
	leaf := cmd + " " + args[0]
	if nested := leaf + " " + args[1]; leafUsage(nested) != "" {
		leaf = nested
	}
	switch usage := leafUsage(leaf); {
	case usage != "":
		_, _ = fmt.Fprintln(stdout, usage)
		if slices.Contains(flagSetLeaves(), leaf) {
			_, _ = io.WriteString(stdout, flagHelp(ctx, args[0], usage, run))
		}
	case cmd == "theme" && slices.Contains([]string{"fonts", "ui"}, args[0]):
		run(ctx, []string{args[0], "--help"}, stdout, io.Discard)
	case hasLeafUsages(cmd):
		return false // unknown or removed: the command says so
	default:
		run(ctx, []string{"--help"}, stdout, io.Discard)
	}
	return true
}

// wantsHelp looks for the flag up to "--"; what follows is text.
func wantsHelp(args []string) bool {
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[:i]
	}
	return slices.Contains(args, "--help") || slices.Contains(args, "-h")
}

// flagHelp is what package flag says of the subcommand's flags, without its
// "Usage of set:" line. The subcommand gets --help alone, so it does nothing else.
func flagHelp(ctx context.Context, sub, usage string, run cliHandler) string {
	var out bytes.Buffer
	run(ctx, []string{sub, "--help"}, io.Discard, &out)
	if flags, own := strings.CutPrefix(out.String(), usage+"\n"); own {
		return flags
	}
	_, flags, _ := strings.Cut(out.String(), "\n")
	return flags
}
