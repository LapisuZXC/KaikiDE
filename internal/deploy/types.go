// Package deploy implements declarative profile application, shell setup, and snapshot rollback.
package deploy

import (
	"context"
	"errors"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
)

const (
	// ProfileBase is the core desktop deployment profile.
	ProfileBase = "base"
	// ProfileExtras is deprecated: it is accepted and does nothing since 0.3.
	ProfileExtras = "extras"

	// PackModuleThemes selects theme definitions, fonts, cursors, wallpapers, emblems, and fastfetch logos.
	PackModuleThemes = "themes"
	// PackModuleWM selects Hyprland user hooks, Waybar, animations, overlays, and hypridle.
	PackModuleWM = "wm"
	// PackModuleApps selects user app templates and declarative targets.
	PackModuleApps = "apps"
	// PackModulePackages selects user extra package lists.
	PackModulePackages = "packages"
	// PackModuleConfig selects app config directories (config/<dir>/ to
	// ~/.config/<dir>/); only a version 2 pack carries it.
	PackModuleConfig = "config"
	// PackModulePlugins selects plugins (plugins/<name>/plugin.json to
	// ~/.config/kaiki/plugins/<name>/); only a version 2 pack carries it.
	PackModulePlugins = "plugins"

	defaultOMBRepo = "https://github.com/ohmybash/oh-my-bash.git"
	shellBeginMark = "# >>> kaiki shell >>>"
	shellEndMark   = "# <<< kaiki shell <<<"
	uwsmBeginMark  = "# >>> kaiki uwsm >>>"
	uwsmEndMark    = "# <<< kaiki uwsm <<<"
)

var (
	// ErrUnknownProfile is returned when an unsupported deploy profile is requested.
	ErrUnknownProfile = errors.New("unknown deploy profile")
	// ErrUnknownShell is returned for a shell KaikiDE has no setup for.
	ErrUnknownShell = errors.New("unknown shell")
	// ErrNoSnapshots is returned when rollback is requested with no recorded snapshots.
	ErrNoSnapshots = errors.New("no deploy snapshots found")
	// ErrSnapshotNotFound is returned when a requested snapshot ID does not exist.
	ErrSnapshotNotFound = errors.New("deploy snapshot not found")
	// ErrInvalidHome is returned when HomeDir or ConfigDir is missing.
	ErrInvalidHome = errors.New("home and config directories are required")
	// ErrMissingGit is returned when oh-my-bash must be cloned without git installed.
	ErrMissingGit = errors.New("git binary not found")
	// ErrDamagedFence is returned when an rc file has one marker of a KaikiDE block without the other.
	ErrDamagedFence = errors.New("damaged KaikiDE block")
	// ErrInvalidPack is returned when a config pack path is invalid or contains unsafe symlinks.
	ErrInvalidPack = errors.New("invalid config pack path")
	// ErrPluginSymlink is returned when the place a pack's plugin goes is a
	// symlink on this machine: a pack does not write through one.
	ErrPluginSymlink = errors.New("a pack does not install a plugin through a symlink")
	// ErrPathOwned is returned when a pack would write a file another
	// installed pack owns.
	ErrPathOwned = errors.New("another pack owns a file of this pack")
	// ErrLaterRun is returned when a rollback would undo a run from under a
	// later one that changed the same pack files.
	ErrLaterRun = errors.New("a later run changed the same files")
	// ErrRemovalPending is returned when an apply would write files of a pack
	// whose removal was cut short.
	ErrRemovalPending = errors.New("the removal of a pack did not finish")
	// ErrSwitchPending is returned for a pack that was not switched on or off to
	// the end.
	ErrSwitchPending = errors.New("a pack is only partly switched")
	// ErrInTheWay is returned when a file nobody asked to replace stands where a
	// switched pack's file has to go.
	ErrInTheWay = errors.New("a file is in the way")
	// ErrPackDisabled is returned when a disabled pack would take over files.
	ErrPackDisabled = errors.New("the pack is disabled")
	// ErrBusy is returned when another run did not finish in time.
	ErrBusy = errors.New("another kaiki command is changing packs or the deployed files")
	// ErrPlanChanged is returned when the plan is not the one the user agreed to.
	ErrPlanChanged = errors.New("the plan changed while you were asked, and nothing was done; run the command again to see the new one")
	// ErrPackNotInstalled is returned when there is no receipt of the pack to remove.
	ErrPackNotInstalled = errors.New("no installed pack is recorded under that name")
)

// Runner executes external commands needed during deploy or status checks.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, string, error)
}

// Deps holds injected paths and platform adapters for deploy operations.
type Deps struct {
	HomeDir   string
	ConfigDir string
	DataDir   string
	// StateDir holds the ledger of files KaikiDE wrote (written.json), shared
	// with theme switches, and the receipts of installed packs (packs/). ""
	// keeps the ledger in memory for one run and the receipts in
	// ~/.local/state/kaiki.
	StateDir   string
	RuntimeDir string
	// WaylandDisplay is the compositor of the session deploy runs in, "" on a TTY or over ssh.
	WaylandDisplay string
	// LoginShell is $SHELL, "" when unknown; ZDotDir is $ZDOTDIR, where zsh
	// looks for its files instead of the home directory.
	LoginShell string
	ZDotDir    string
	OMBRepo    string
	Version    string
	Runner     Runner
	LookPath   func(string) (string, error)
	ApplyTheme func(ctx context.Context, dryRun bool) error
	ApplyAnim  func(ctx context.Context, dryRun bool) error
	// Now names snapshots; nil means time.Now. Tests freeze it.
	Now func() time.Time
	// IdleTimeouts are the desktop settings hypridle.conf is rendered with;
	// nil means the shipped defaults.
	IdleTimeouts func() hypridle.Timeouts
}

// ApplyOptions controls deploy apply behavior.
// Shells and Autostart are opt-in: shell rc files and session autostart change only on request.
type ApplyOptions struct {
	Profiles    []string
	DryRun      bool
	Shells      []Shell // the shells to set up; none leaves every rc file alone
	Autostart   bool    // TTY1 Hyprland autostart in ~/.bash_profile
	SkipOMB     bool
	SkipSystemd bool
	// Shown is the dry run the user agreed to; another plan is ErrPlanChanged.
	Shown *ApplyReport
	// autostartUnread says why the autostart asked for is not written, "" when it is.
	autostartUnread string
}

// RollbackOptions controls deploy rollback behavior.
type RollbackOptions struct {
	SnapshotID string
	DryRun     bool
	// All undoes every recorded run, back to before the first one, and keeps
	// the files the user changed since. SnapshotID is ignored then.
	All bool
	// Shown is the dry run the user agreed to; another plan is ErrPlanChanged.
	Shown *RollbackReport
}

// PackOptions controls idempotent config pack application.
type PackOptions struct {
	Path string
	// Source, when set, is shown in the report instead of Path: the git URL
	// that Path is a fresh clone of.
	Source string
	// Pack, when set, selects packs/<Pack>/ of a shared repository at Path
	// instead of a pack at its root.
	Pack    string
	DryRun  bool
	Modules []string
	// ReplaceConfig names the config/<dir> directories the pack may write
	// although the user has files of their own there.
	ReplaceConfig []string
	// TakeOver lets the pack write files another installed pack owns and moves
	// their ownership to it.
	TakeOver bool
	// ReplaceEdited names the files the pack may write although the user has
	// changed them since it last did; ReplaceAllEdited names all of them. The
	// user's versions are kept among the pack's saved files.
	ReplaceEdited []string
	// Shown is the dry run the user agreed to; another plan is ErrPlanChanged.
	Shown *PackReport
}

// PackReport summarizes a config pack apply run.
type PackReport struct {
	PackPath string `json:"pack_path"`
	PackName string `json:"pack_name,omitempty"`
	// Pack is the folder of packs/ that was selected with --pack; PackPath is
	// then the shared repository it came from.
	Pack string `json:"pack,omitempty"`
	// PackID is the name the pack is recorded under, the one kaiki pack list
	// shows: its name in pack.json, or its folder's when that is no plain name.
	PackID string `json:"pack_id,omitempty"`
	// TakenOver are the files --take-over moves from other packs to this one.
	TakenOver []TakenPath `json:"taken_over,omitempty"`
	// Disabled says the pack is switched off and stays so.
	Disabled bool `json:"disabled,omitempty"`
	// Description, PackVersion and Homepage come from pack.json.
	Description string `json:"description,omitempty"`
	PackVersion string `json:"pack_version,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	// Packages lists packages/pkg_user.lst of the pack. KaikiDE never installs
	// packages itself (no sudo for user configuration), so they are only shown.
	Packages []string `json:"packages,omitempty"`
	// AURPackages lists packages/pkg_aur.lst: pacman cannot install these, so
	// they are shown apart, for an AUR helper.
	AURPackages []string `json:"aur_packages,omitempty"`
	// BindConflicts are keys the pack's Hyprland files bind that the user's
	// Hyprland config binds already. A warning only: the pack still applies.
	BindConflicts []BindConflict `json:"bind_conflicts,omitempty"`
	// ConfigSkipped are the config/<dir> directories the pack left alone.
	ConfigSkipped []ConfigSkip `json:"config_skipped,omitempty"`
	// Plugins are the plugins the pack installs, with the commands their bar
	// buttons run.
	Plugins []PluginPlan `json:"plugins,omitempty"`
	// Targets are the theme targets of the pack's targets.json: what each
	// theme switch writes and runs once it is installed.
	Targets []TargetPlan `json:"targets,omitempty"`
	// BuiltinTargets are the built-in theme targets that file switches on or
	// off compared with the user's present targets.json.
	BuiltinTargets []BuiltinTargetPlan `json:"builtin_targets,omitempty"`
	// Edited are the files of the pack that the user had changed, and that
	// therefore stay as they are.
	Edited []EditedFile `json:"edited,omitempty"`
	// Kept, KeptDirs and Returned tell of files an earlier version of the pack
	// had and this one has not, as RemoveReport does for those of a pack that
	// goes. Saved are edited files that were moved or replaced.
	Kept     []KeptFile  `json:"kept,omitempty"`
	KeptDirs []KeptFile  `json:"kept_dirs,omitempty"`
	Saved    []SavedFile `json:"saved,omitempty"`
	Returned []TakenPath `json:"returned,omitempty"`
	// DroppedPackages and DroppedAURPackages are names only the earlier version
	// brought and nothing else needs.
	DroppedPackages    []string `json:"dropped_packages,omitempty"`
	DroppedAURPackages []string `json:"dropped_aur_packages,omitempty"`
	// FontApps are the programs that file gives the theme's fonts to.
	FontApps []string `json:"font_apps,omitempty"`
	// Notes are things the user should know before agreeing to the plan.
	Notes []string `json:"notes,omitempty"`
	// PackNotes are the "notes" of pack.json: the pack author's words, kept
	// apart from Notes so they are never printed as kaiki's own.
	PackNotes []string `json:"pack_notes,omitempty"`
	// Backups are the copies of user files kept as <file>.kaiki-backup before
	// the pack replaced them; in a dry run, the copies it would keep.
	Backups    []string `json:"backups,omitempty"`
	Modules    []string `json:"modules,omitempty"`
	DryRun     bool     `json:"dry_run"`
	SnapshotID string   `json:"snapshot_id,omitempty"`
	Replaced   int      `json:"replaced"`
	Added      int      `json:"added"`
	// Removed counts the files of the earlier version that are gone.
	Removed int            `json:"removed,omitempty"`
	Actions []ActionResult `json:"actions"`

	fontsChanged bool
}

// EditedFile is a file the user had changed since the pack wrote it.
type EditedFile struct {
	Path string `json:"path"`
	// NewVersion is where the pack's version is kept when that changed as well.
	NewVersion string `json:"new_version,omitempty"`
}

// TakenPath is a file a pack takes over, and the pack that owned it.
type TakenPath struct {
	Path string `json:"path"`
	Pack string `json:"pack"`
}

// BuiltinTargetPlan is one built-in theme target a pack switches on or off.
type BuiltinTargetPlan struct {
	Name string `json:"name"`
	On   bool   `json:"on"`
	// Writes says what an opt-in target that is switched on writes to.
	Writes string `json:"writes,omitempty"`
}

// TargetPlan is one theme target a pack declares in apps/targets.json.
type TargetPlan struct {
	Name string `json:"name"`
	// Output is the file each theme switch writes, with ~ expanded, or as the
	// pack has it when it is not a path a theme switch accepts.
	Output string `json:"output"`
	// ReloadCmd is the command each theme switch then runs.
	ReloadCmd []string `json:"reload_cmd,omitempty"`
}

// BindConflict is one key that a pack binds and a file under
// ~/.config/hypr binds too. Hyprland runs both binds.
type BindConflict struct {
	// Keys is the combination with modifiers in a fixed order, "SUPER+SHIFT+O".
	Keys string `json:"keys"`
	// PackFile is the pack's file, relative to the pack.
	PackFile string `json:"pack_file"`
	// File is the user's file, relative to ~/.config/hypr, and Description
	// what its bind says it does (empty when it has no description).
	File        string `json:"file"`
	Description string `json:"description,omitempty"`
}

// ConfigSkip is one config/<dir> of a pack that was not written.
type ConfigSkip struct {
	Dir    string `json:"dir"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
	// Existing names up to three of the user's files found there, relative
	// to Path; More says there are others.
	Existing []string `json:"existing,omitempty"`
	More     bool     `json:"more,omitempty"`
	// Replaceable says --replace-config=<dir> would apply the directory.
	Replaceable bool `json:"replaceable"`
	// NewVersion is where the pack's version of a directory it is already in was
	// put.
	NewVersion string `json:"new_version,omitempty"`
}

// PackExportOptions controls modular DE pack export.
type PackExportOptions struct {
	Output      string
	Name        string
	Description string
	Modules     []string
}

// PackExportReport summarizes a modular DE pack export run.
type PackExportReport struct {
	Output  string   `json:"output"`
	Name    string   `json:"name"`
	Archive bool     `json:"archive"`
	Modules []string `json:"modules"`
	Files   int      `json:"files"`
	Paths   []string `json:"paths,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// PackModuleSpec configures one module inside pack.json.
type PackModuleSpec struct {
	Enabled  *bool  `json:"enabled,omitempty"`
	Strategy string `json:"strategy,omitempty"`
}

// PackManifest describes a portable modular DE pack in pack.json.
type PackManifest struct {
	Version     int    `json:"version"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	PackVersion string `json:"pack_version,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	// Notes are short lines for the user (a step to run once after the
	// apply), printed in the plan and after the apply.
	Notes   []string                  `json:"notes,omitempty"`
	Modules map[string]PackModuleSpec `json:"modules,omitempty"`
}

// ActionResult records the outcome of a single deploy or rollback step.
type ActionResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Path   string `json:"path,omitempty"`
	Detail string `json:"detail,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ApplyReport summarizes a deploy apply run.
type ApplyReport struct {
	Profiles   []string       `json:"profiles"`
	DryRun     bool           `json:"dry_run"`
	SnapshotID string         `json:"snapshot_id,omitempty"`
	OMBCloned  bool           `json:"omb_cloned"`
	Actions    []ActionResult `json:"actions"`
}

// RollbackReport summarizes a deploy rollback run.
type RollbackReport struct {
	SnapshotID string `json:"snapshot_id"`
	DryRun     bool   `json:"dry_run"`
	Restored   int    `json:"restored"`
	Removed    int    `json:"removed"`
	OMBRemoved bool   `json:"omb_removed"`
	// Snapshots is how many runs a rollback of all of them undid, and Kept how
	// many files a rollback left because they are the user's by now.
	Snapshots int            `json:"snapshots,omitempty"`
	Kept      int            `json:"kept,omitempty"`
	Actions   []ActionResult `json:"actions"`
}

// StatusReport summarizes the current deployment and environment readiness.
type StatusReport struct {
	Configured     bool              `json:"configured"`
	Profiles       []string          `json:"profiles,omitempty"`
	LatestSnapshot string            `json:"latest_snapshot,omitempty"`
	SnapshotCount  int               `json:"snapshot_count"`
	OMBInstalled   bool              `json:"omb_installed"`
	BashrcFenced   bool              `json:"bashrc_fenced"`
	ZshrcFenced    bool              `json:"zshrc_fenced"`
	FishConfigured bool              `json:"fish_configured"`
	SystemdEnabled map[string]bool   `json:"systemd_enabled"`
	Fonts          map[string]string `json:"fonts,omitempty"`
}

// BackupEntry describes one backed-up target path inside a snapshot.
type BackupEntry struct {
	TargetPath    string `json:"target_path"`
	BackupRelPath string `json:"backup_rel_path,omitempty"`
	Existed       bool   `json:"existed"`
	Mode          uint32 `json:"mode,omitempty"`
	// WrittenSHA256 is the content the run left in the file, when it changed
	// it; a file with another hash was changed since. Older snapshots have none.
	WrittenSHA256 string `json:"written_sha256,omitempty"`
	// Pack names the pack whose run owns the file, or whose receipt it is when
	// Receipt is set. Empty for files that are shared or not a pack's.
	Pack    string `json:"pack,omitempty"`
	Receipt bool   `json:"receipt,omitempty"`
	// KaikiWrote says the write ledger knew the file, as it was before the run,
	// for KaikiDE's own output.
	KaikiWrote bool `json:"kaiki_wrote,omitempty"`
	// RestoredSHA256 is what the removal of a pack left in the file: the version
	// from before the pack, a saved edit, or a package list without the pack's
	// names. Unlike WrittenSHA256 it is not KaikiDE's own output.
	RestoredSHA256 string `json:"restored_sha256,omitempty"`
	// SavedFrom is set for the copy a removal made of an edited file: the path
	// the edit was at. The copy goes only when the edit is back there.
	SavedFrom string `json:"saved_from,omitempty"`
	// Unread says something was at the path that could not be read, and that the
	// run left it alone, as every rollback has to.
	Unread bool `json:"unread,omitempty"`
}

// SnapshotManifest stores the reversible state captured before a deploy apply run.
type SnapshotManifest struct {
	ID        string        `json:"id"`
	CreatedAt string        `json:"created_at"`
	Profiles  []string      `json:"profiles"`
	OMBCloned bool          `json:"omb_cloned"`
	HomeDir   string        `json:"home_dir"`
	Files     []BackupEntry `json:"files"`
	// CreatedDirs are the directories that did not exist before the run,
	// deepest first; rollback removes those that are empty again.
	CreatedDirs []string `json:"created_dirs,omitempty"`
	// Recorded says the run got as far as noting what it wrote: from then on a
	// file without WrittenSHA256 is one the run left as it was.
	Recorded bool `json:"recorded,omitempty"`
}
