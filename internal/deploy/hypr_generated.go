package deploy

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

func (s *Service) hyprGeneratedPath() string {
	return filepath.Join(s.deps.ConfigDir, "kaiki", "generated", "hypr-kaiki.lua")
}

func (s *Service) featureStore() feature.Store {
	return feature.NewStore(filepath.Join(s.deps.ConfigDir, "kaiki"), s.stateDir())
}

// renderHypr is the generated Hyprland file for the parts that are on now. A
// features.json that does not parse leaves the last choice in force.
func (s *Service) renderHypr() []byte {
	off, _ := s.featureStore().InForce()
	return []byte(renderHyprKaikiLua(append(offLines(off), s.offPluginLines()...), offAutostart(off)))
}

// SyncHypr brings the generated Hyprland file in line with the parts that are
// off and reports whether it changed. Only a deploy creates the file: without
// one Hyprland does not load it, and after a rollback it must stay gone.
func (s *Service) SyncHypr() (bool, error) {
	have, err := os.ReadFile(filepath.Clean(s.hyprGeneratedPath()))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	want := s.renderHypr()
	if bytes.Equal(have, want) {
		return false, nil
	}
	return true, writeAtomic(s.hyprGeneratedPath(), want, 0o644)
}

// offLines are the commands of the parts in off.
func offLines(off []feature.ID) [][]string {
	var lines [][]string
	for _, part := range feature.All() {
		if slices.Contains(off, part.ID) {
			lines = append(lines, part.CommandLines()...)
		}
	}
	return lines
}

// offAutostart marks the programs that the parts in off have the session start:
// the first word and those that follow it.
func offAutostart(off []feature.ID) [][]string {
	var lines [][]string
	for _, part := range feature.All() {
		if start := part.Autostart; start.Program != "" && slices.Contains(off, part.ID) {
			lines = append(lines, append([]string{start.Program}, start.Words...))
		}
	}
	return lines
}

// offPluginLines are the clicks of the plugins that are switched off: a pack
// may put the same on a key. A plugins.json that does not parse takes no bind;
// the command itself refuses then.
func (s *Service) offPluginLines() [][]string {
	names, err := s.pluginStore().Disabled()
	if err != nil {
		return nil
	}
	var lines [][]string
	for _, name := range names {
		if plugin.ValidName(name) {
			lines = append(lines, []string{"plugin", "run", name}, []string{"ui", "plugin:" + name})
		}
	}
	return lines
}

// renderBindFilter is the Lua that skips the binds that run a command in off. The
// file loads before every bind file, so a bind is skipped wherever it stands
// and whatever key it was moved to, and no file of the user's changes. A bind
// that runs a Lua function is not recognised and stays.
func renderBindFilter(off, autostart [][]string) string {
	return fmt.Sprintf(bindFilterLua, luaLists(off), luaLists(autostart))
}

func luaLists(off [][]string) string {
	var lines []string
	for _, args := range off {
		quoted := make([]string, 0, len(args))
		for _, arg := range args {
			quoted = append(quoted, strconv.Quote(arg))
		}
		lines = append(lines, "\t{ "+strings.Join(quoted, ", ")+" },\n")
	}
	return strings.Join(lines, "")
}

// bindFilterLua follows feature.Part.Runs. It puts the real functions back
// first, so a Lua state that outlives a reload never filters twice.
const bindFilterLua = `
-- The parts and plugins that are switched off (kaiki feature list, kaiki plugin list): a bind that
-- only runs one of these commands is skipped, and its key stays free.
local kaiki_off = {
%s}
-- What the session starts for them: hl.exec_cmd passes over a command with this first word and
-- the others after it.
local kaiki_off_autostart = {
%s}
if hl and hl.bind and hl.dsp and hl.dsp.exec_cmd then
	local real = rawget(_G, "kaiki_real_hl")
	if real then
		hl.bind, hl.dsp.exec_cmd = real.bind, real.exec_cmd
		hl.exec_cmd = real.start or hl.exec_cmd
		kaiki_real_hl = nil
	end
	if #kaiki_off > 0 then
		real = { bind = hl.bind, exec_cmd = hl.dsp.exec_cmd, start = hl.exec_cmd }
		kaiki_real_hl = real
		local commands = setmetatable({}, { __mode = "k" })

		local function base(word)
			return (word or ""):match("([^/]*)$")
		end

		-- The words of one plain command and where its program stands, behind uwsm app or not.
		local function plain(command)
			if type(command) ~= "string" or command:find("[;|&<>()` + "`" + `\n]") then
				return {}, 1
			end
			local words = {}
			for word in command:gmatch("%%S+") do
				words[#words + 1] = word
			end
			local at = 1
			if base(words[1]) == "uwsm" and words[2] == "app" then
				at = 3
			elseif base(words[1]) == "uwsm-app" then
				at = 2
			end
			if words[at] == "--" then
				at = at + 1
			end
			return words, at
		end

		local function is_off(command)
			local words, at = plain(command)
			if base(words[at]) ~= "kaiki" then
				return false
			end
			local args = {}
			for i = at + 1, #words do
				if words[i]:sub(1, 1) ~= "-" then
					args[#args + 1] = words[i]
				end
			end
			for _, line in ipairs(kaiki_off) do
				local same = #args >= #line
				for i, word in ipairs(line) do
					same = same and args[i] == word
				end
				if same then
					return true
				end
			end
			return false
		end

		local function is_off_autostart(command)
			local words, at = plain(command)
			for _, line in ipairs(kaiki_off_autostart) do
				local found = base(words[at]) == line[1] and 2 or 0
				for i = at + 1, #words do
					if found > 1 and base((words[i]:gsub("[\"']", ""))) == line[found] then
						found = found + 1
					end
				end
				if found > #line then
					return true
				end
			end
			return false
		end

		if hl.exec_cmd and #kaiki_off_autostart > 0 then
			hl.exec_cmd = function(command, ...)
				if not is_off_autostart(command) then
					return real.start(command, ...)
				end
			end
		end
		hl.dsp.exec_cmd = function(command, ...)
			local dispatcher = real.exec_cmd(command, ...)
			if dispatcher ~= nil and is_off(command) then
				commands[dispatcher] = true
			end
			return dispatcher
		end
		hl.bind = function(keys, dispatcher, ...)
			if dispatcher ~= nil and commands[dispatcher] then
				-- A config may keep the bind to switch it later: every method
				-- of the one it gets does nothing.
				return setmetatable({}, { __index = function() return function() end end })
			end
			return real.bind(keys, dispatcher, ...)
		end
	end
end
`
