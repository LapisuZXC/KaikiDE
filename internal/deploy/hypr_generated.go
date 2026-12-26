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
	return []byte(renderHyprKaikiLua(append(offLines(off), s.offPluginLines()...)))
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
func renderBindFilter(off [][]string) string {
	var lines []string
	for _, args := range off {
		quoted := make([]string, 0, len(args))
		for _, arg := range args {
			quoted = append(quoted, strconv.Quote(arg))
		}
		lines = append(lines, "\t{ "+strings.Join(quoted, ", ")+" },\n")
	}
	return fmt.Sprintf(bindFilterLua, strings.Join(lines, ""))
}

// bindFilterLua follows feature.Part.Runs. It puts the real functions back
// first, so a Lua state that outlives a reload never filters twice.
const bindFilterLua = `
-- The parts and plugins that are switched off (kaiki feature list, kaiki plugin list): a bind that
-- only runs one of these commands is skipped, and its key stays free.
local kaiki_off = {
%s}
if hl and hl.bind and hl.dsp and hl.dsp.exec_cmd then
	local real = rawget(_G, "kaiki_real_hl")
	if real then
		hl.bind, hl.dsp.exec_cmd = real.bind, real.exec_cmd
		kaiki_real_hl = nil
	end
	if #kaiki_off > 0 then
		real = { bind = hl.bind, exec_cmd = hl.dsp.exec_cmd }
		kaiki_real_hl = real
		local commands = setmetatable({}, { __mode = "k" })

		local function is_off(command)
			if type(command) ~= "string" or command:find("[;|&<>()` + "`" + `\n]") then
				return false
			end
			local words = {}
			for word in command:gmatch("%%S+") do
				words[#words + 1] = word
			end
			local function base(i)
				return (words[i] or ""):match("([^/]*)$")
			end
			local at = 1
			if base(1) == "uwsm" and words[2] == "app" then
				at = 3
			elseif base(1) == "uwsm-app" then
				at = 2
			end
			if words[at] == "--" then
				at = at + 1
			end
			if base(at) ~= "kaiki" then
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
