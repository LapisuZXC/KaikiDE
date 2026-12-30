import QtQuick
import QtQuick.Layouts
import Quickshell

// Settings hub section: what KaikiDE is put together from. A built-in part has
// a switch, which acts at once and loses nothing. A pack's row opens what
// switching the pack off or on, or removing it, would do, as kaikid plans it;
// the button under that plan does it. kaikid runs only the plan that was shown,
// which the request names by its hash, and takes no paths. A pack is applied
// and upgraded in a terminal, since it brings code that runs.
SettingsSection {
    id: root

    sectionId: "parts"
    capturesKeys: pluginPage.typing
    hint: pluginPage.typing ? "Enter keep the text"
        : root.openPlugin !== "" ? "↑↓/jk move · Enter choose · ←→ step · R reset one"
        : root.openName !== "" ? "↑↓/jk move · Enter choose" + (planList.activeFocus && planList.count > 0 ? " · Y copy path" : "")
        : "↑↓/jk move · " + ({ part: "Enter switch · ", pack: "Enter what it would do · Del remove · ", plugin: "Enter open · " }[root.currentKind] || "") + "R reload"
    // The plan takes Escape, to go back to the list.
    listOpen: openName !== "" || openPlugin !== ""
    entryItem: openName !== "" ? backButton : openPlugin !== "" ? pluginPage.backButton : partList

    // The rows of both groups, in the form PartsRow takes.
    readonly property var rows: {
        var out = [];
        function group(title, items) {
            items.forEach(function(it, i) { out.push(Object.assign({}, it, { groupTitle: i === 0 ? title : "" })); });
        }
        function note(text, warn) { return { kind: "note", text: text, warn: !!warn }; }
        function rowsOf(kind, items) { return items.map(function(it) { return Object.assign({}, it, { kind: kind }); }); }

        var parts = [];
        rowsOf("part", kaiki.features).forEach(function(p) {
            parts.push(p);
            if (p.problem) parts.push(note(p.title + ": " + p.problem + ".", true));
        });
        if (parts.length === 0) parts.push(note(kaiki.connected ? "The kaikid that runs is older than this shell and has no switches. Restart it: systemctl --user restart kaikid" : "Known once kaikid runs."));
        if (kaiki.featuresProblem !== "") parts.push(note(kaiki.featuresProblem + ". The last choice that could be read is in force.", true));
        group("Built in", parts);
        var packs = [], shown = {};
        root.packs.forEach(function(p) {
            packs.push(Object.assign({}, p, { kind: "pack" }));
            (p.plugins || []).forEach(function(name) {
                var plugin = root.pluginNamed(name);
                if (plugin) packs.push(Object.assign({}, plugin, { kind: "plugin", nested: true }));
                shown[name] = true;
            });
        });
        // A folder the user made: no pack brought it.
        packs = packs.concat(rowsOf("plugin", root.plugins.filter(function(p) { return !shown[p.name]; })));
        group("Packs", packs.length > 0 ? packs : [root.problem !== "" ? note(root.problem, true)
            : note(!root.loaded ? "Reading the packs..." : "None yet. A pack adds keybinds, app settings, themes or plugins, and can be taken off again. One that was applied before KaikiDE kept records shows here after you apply it again.")]);
        return out;
    }
    readonly property string currentKind: (root.rows[partList.currentIndex] || {}).kind || ""

    // v1/packs.get, or why there is none.
    property var packs: []
    // v1/plugins.list, and the plugin whose page is open, "" for none.
    property var plugins: []
    property string openPlugin: ""
    property bool loaded: false
    property string problem: ""

    // The pack whose plan is open, "" for the list, and what the plan is of:
    // "enable", "disable" or "remove".
    property string openName: ""
    property string action: ""
    // v1/packs.plan's answer, null until it comes, or why there is none.
    property var plan: null
    property string refusal: ""
    // Only the last request for a plan is answered.
    property int planAsk: 0
    // The plan came under the pointer of whoever opened it: the second half of a
    // double click must not press its button.
    property double planShownAt: 0
    // A built-in part is being switched.
    property bool turning: false
    // One run at a time, also one begun before the hub was closed and opened.
    readonly property bool running: kaiki.packRun !== null

    readonly property var openPack: root.packNamed(openName)
    readonly property var verbs: ({ enable: "Turn on", disable: "Turn off", remove: "Remove" })
    readonly property string command: "kaiki pack " + action + " " + openName

    function pluginNamed(name) {
        return root.plugins.filter(function(p) { return p.name === name; })[0] || null;
    }

    function takePlugins(res) {
        root.plugins = res.plugins;
        if (root.openPlugin !== "" && !root.pluginNamed(root.openPlugin)) root.closePlugin();
    }

    function closePlugin() {
        // A click on Back leaves the keyboard in a text row: taking it away
        // saves the text while the plugin is still the open one.
        if (pluginPage.typing) pluginPage.forceActiveFocus();
        root.openPlugin = "";
        root.focusOn(partList);
    }

    // Changes one plugin; the answer is the list as it is then.
    function setPlugin(change, said) {
        var name = root.openPlugin;
        kaiki.call("v1/plugins.set", Object.assign({ name: name }, change), function(res, err) {
            if (res) root.takePlugins(res);
            // The rows show what is saved, not what was asked for.
            else root.plugins = root.plugins.slice();
            root.statusMessage(err ? root.failure(err) : said, !!err);
        });
    }

    function packNamed(name) {
        return root.packs.filter(function(p) { return p.name === name; })[0] || null;
    }

    // What can be planned for a pack. The first is what its row opens.
    function actionsOf(pack) {
        if (!pack || pack.status === "unreadable") return [];
        if (pack.status === "removing") return ["remove"];
        if (pack.status === "enabling") return ["enable", "disable"];
        if (pack.status === "disabling") return ["disable", "enable"];
        if (pack.enabled) return (pack.switched_off || []).length > 0 ? ["enable", "disable", "remove"] : ["disable", "remove"];
        return (pack.loaded || []).length > 0 ? ["disable", "enable", "remove"] : ["enable", "remove"];
    }

    // The rest of them while a plan is open. A string, so that reading the packs
    // again leaves the buttons, and the keyboard on one of them, alone.
    readonly property string otherActions: root.actionsOf(root.openPack).filter(function(a) { return a !== root.action; }).join(" ")

    // A name may be 128 characters long.
    function shortName(name) {
        return name.length > 32 ? name.slice(0, 18) + "…" + name.slice(-13) : name;
    }

    function files(n) {
        return n + (n === 1 ? " file" : " files");
    }

    function failure(err) {
        return err.code === -32601 ? "The kaikid that runs is older than this shell and cannot do this. Restart it: systemctl --user restart kaikid" : err.message;
    }

    function load() {
        // What stands in for an off part changes without a word from kaikid.
        kaiki.refreshFeatures();
        kaiki.call("v1/plugins.list", null, function(res) {
            if (res) root.takePlugins(res);
        });
        kaiki.call("v1/packs.get", null, function(res, err) {
            root.loaded = true;
            root.problem = err ? root.failure(err) : "";
            root.packs = res ? res.packs : [];
            if (res && root.openName !== "" && !root.openPack && !root.running) {
                root.statusMessage(root.shortName(root.openName) + " is not installed any more", false);
                root.close();
            }
        });
    }

    function focusOn(item) {
        // A section that is not showing does not take the keyboard.
        if (root.activeFocus) item.forceActiveFocus();
        else item.focus = true;
    }

    // What Enter or a click on a row does.
    function pick(row) {
        if (row.kind === "pack") root.open(row, "");
        else if (row.kind === "part") root.turn(row);
        else if (row.kind === "plugin") {
            root.openPlugin = row.name;
            root.focusOn(pluginPage.backButton);
        }
    }

    function askRemove(row) {
        if (row.kind === "pack") root.open(row, "remove");
        else if (row.kind === "part") root.statusMessage(row.title + " is built in: it can be turned off, not removed", false);
        else if (row.kind === "plugin") root.statusMessage(row.nested ? "A plugin goes with its pack: remove that one" : "Delete its folder to remove it: " + row.dir, false);
    }

    // Switches a built-in part. Its answer comes once the part has stopped.
    function turn(part) {
        if (root.turning) return;
        var on = !part.enabled;
        root.turning = true;
        root.statusMessage((on ? "Turning on " : "Turning off ") + part.title + "...", false);
        kaiki.call("v1/features.set", { id: part.id, enabled: on }, function(res, err) {
            root.turning = false;
            if (res) kaiki.takeFeatures(res);
            root.statusMessage(err ? root.failure(err) : part.title + (on ? " is on" : " is off. Kept: " + part.stays), !!err);
        });
    }

    function open(pack, action) {
        var can = root.actionsOf(pack);
        if (can.length === 0) {
            root.statusMessage(pack.name + ": " + (pack.error || "nothing can be done with it here"), true);
            return;
        }
        root.openName = pack.name;
        root.ask(can.indexOf(action) >= 0 ? action : can[0]);
        root.focusOn(backButton);
    }

    function close() {
        root.openName = "";
        root.plan = null;
        root.refusal = "";
        root.planAsk++;
        root.focusOn(partList);
    }

    // Shows the plan of an action in place of what is shown.
    function ask(action) {
        root.action = action;
        root.plan = null;
        root.refusal = "";
        root.refresh();
    }

    // Shows another plan of the same pack. The buttons for it change places with
    // each other, so the second half of a double click would press the next one.
    function turnTo(action) {
        if (root.running || (!root.plan && root.refusal === "")) return;
        if (Date.now() - root.planShownAt < Qt.styleHints.mouseDoubleClickInterval) return;
        root.ask(action);
        root.focusOn(backButton);
    }

    // Plans again; a plan that is still the same stays as it is on screen.
    function refresh() {
        var turn = ++root.planAsk;
        kaiki.call("v1/packs.plan", { name: root.openName, action: root.action }, function(res, err) {
            if (turn !== root.planAsk) return;
            if (res && root.plan && root.plan.plan === res.plan) return;
            if (root.plan) {
                root.statusMessage("Something changed on the disk: this is the new plan", false);
                root.focusOn(backButton);
            }
            root.plan = res;
            root.refusal = err ? root.failure(err) : "";
            root.planShownAt = Date.now();
            planList.showRow(0);
        });
    }

    function run() {
        if (!root.plan || root.running || root.plan.report.unchanged) return;
        if (Date.now() - root.planShownAt < Qt.styleHints.mouseDoubleClickInterval) return;
        var name = root.openName, action = root.action;
        var words = { enable: "Turning on ", disable: "Turning off ", remove: "Removing " }[action] + root.shortName(name);
        root.statusMessage(words + "...", false);
        kaiki.runPack({ name: name, action: action, words: words, notes: root.plan.report.notes || [], told: false }, root.plan.plan);
    }

    function ended(run, res, err) {
        run.told = true;
        root.load();
        var here = root.openName === run.name && root.action === run.action;
        if (res) {
            root.statusMessage(root.outcome(res, kaiki.newNotes(run, res)), false);
            if (here) root.close();
            return;
        }
        root.statusMessage(err.code === -32004 ? "Nothing was done: something changed since this plan was made. Read the new one." : root.failure(err), true);
        if (!here) return;
        root.ask(run.action);
        root.focusOn(backButton);
    }

    function outcome(res, notes) {
        var name = root.shortName(res.name);
        var done = res.action === "remove" ? name + " is removed. To undo it: kaiki deploy rollback" : name + " is " + (res.report.enabled ? "on" : "off");
        return [done].concat(notes).join("\n");
    }

    // The plan as rows, { title, path, note, warn }; the first of a group carries
    // its title. All of it comes from the fields of the report.
    readonly property var planRows: {
        var out = [], r = root.plan ? root.plan.report : null;
        if (!r) return out;
        function group(title, items, warn) {
            var many = items.length > 5 ? " (" + items.length + ")" : "";
            items.forEach(function(it, i) { out.push(Object.assign({ groupTitle: i === 0 ? title + many : "", warn: !!warn }, it)); });
        }
        function acts(status) {
            return (r.actions || []).filter(function(a) { return a.status === status; }).map(function(a) {
                // The record of a pack is no file of the user's.
                if (a.name === "receipt") return { path: "", note: a.detail };
                if (a.name === "package-list" && status === "would-remove") return { path: a.path, note: "it held only package names of the pack" };
                return { path: a.path, note: a.detail || "" };
            });
        }
        var saved = (r.saved || []).map(function(s) { return { path: s.path, note: "to " + s.saved_as }; });
        var moved = {};
        saved.forEach(function(s) { moved[s.path] = true; });
        var back = acts("would-restore"), named = {};
        back.forEach(function(a) { named[a.path] = true; });
        (r.returned || []).forEach(function(t) {
            if (!named[t.path]) back.push({ path: t.path, note: "belongs to pack " + t.pack + " again" });
        });
        group("Keys that would do two things", (r.bind_conflicts || []).map(function(b) {
            return { path: b.keys, note: "bound in " + b.pack_file + " of the pack and in your " + b.file + (b.description ? " (" + b.description + ")" : "") };
        }), true);
        group("Switched off", acts("would-disable"));
        group("Switched on", acts("would-enable"));
        group("Your edited files move out of the way", saved);
        group("Goes", acts("would-remove").filter(function(a) { return !moved[a.path]; }));
        group("Comes back", back);
        group("Changes", acts("would-change"));
        group("Stays", (r.kept_dirs || []).map(function(k) { return { path: k.path, note: "the whole folder: " + k.reason }; })
            .concat((r.kept || []).map(function(k) {
                return { path: k.path, note: k.reason + (k.prior ? "; the version from before the pack is " + k.prior : "") };
            })));
        group("Still in use while the pack is off", (r.in_force || []).map(function(f) { return { path: f.path || "", note: f.does }; }));
        if (r.session) group("Until you log out", [{ path: "", note: "Programs that its Hyprland files started, and environment variables that they set, stay." }]);
        var packages = (r.packages || []).concat(r.aur_packages || []);
        if (packages.length > 0) group("Packages stay installed", [{ path: "", note: packages.join(" ") }]);
        group("Good to know", (r.notes || []).map(function(n) { return { path: "", note: n }; }));
        return out;
    }

    // The line above the plan.
    readonly property string planLead: {
        if (root.refusal !== "") return "This cannot be done now.";
        if (!root.plan) return "Working out what would change...";
        if (root.plan.report.unchanged) return "It is " + (root.plan.report.enabled ? "on" : "off") + " already: there is nothing to do.";
        if (root.plan.report.resumed) {
            var begun = root.openPack ? root.openPack.status : "";
            if (root.action === "enable" && begun === "disabling") return "Turning it off did not finish. This would turn it on again:";
            if (root.action === "disable" && begun === "enabling") return "Turning it on did not finish. This would turn it off again:";
            return "This was begun before and did not finish. It would go on from there:";
        }
        return { enable: "Turning it on would do this. Nothing has changed yet.", disable: "Turning it off would do this. Nothing has changed yet.",
            remove: "Removing it would do this. A snapshot is taken first. Nothing has changed yet." }[root.action];
    }

    function handleKey(event) {
        if (root.openPlugin !== "") {
            if (event.key === Qt.Key_Escape) {
                root.closePlugin();
                return true;
            }
            if (event.key !== Qt.Key_R) return false;
            if (root.focusKey === "" || !pluginPage.isChanged(root.focusKey)) root.statusMessage("R takes a setting you changed back to its default", false);
            else pluginPage.send(root.focusKey, null);
            return true;
        }
        if (root.openName !== "") {
            if (event.key === Qt.Key_Escape) {
                root.close();
                return true;
            }
            // Under the plan the keyboard comes to Back, whichever is nearer.
            if (planList.activeFocus && (event.key === Qt.Key_Down || event.key === Qt.Key_J)) {
                root.focusOn(backButton);
                return true;
            }
            var line = planList.activeFocus ? root.planRows[planList.currentIndex] : null;
            if (event.key !== Qt.Key_Y || !line || !line.path) return false;
            Quickshell.clipboardText = line.path;
            root.statusMessage("Copied " + line.path, false);
            return true;
        }
        if (event.key !== Qt.Key_R) return false;
        root.load();
        return true;
    }

    // The window closes on an Escape shortcut, which wins over a key handler
    // unless the item with the keyboard claims the key first.
    Keys.onShortcutOverride: function(event) {
        event.accepted = event.key === Qt.Key_Escape && (root.openName !== "" || root.openPlugin !== "");
    }

    // Packs change behind the hub's back: a terminal, an edit of a file.
    function showNow() {
        root.load();
        if (root.openName !== "" && !root.running) root.refresh();
    }
    onVisibleChanged: if (visible) showNow()
    Component.onCompleted: {
        if (visible) showNow();
        if (kaiki.packRun) root.statusMessage(kaiki.packRun.words + "...", false);
    }

    Connections {
        target: root.kaiki
        function onConnectedChanged() {
            if (root.visible && root.kaiki.connected) root.showNow();
        }
        function onPackRunEnded(run, res, err) { root.ended(run, res, err); }
        // A command in a terminal, or a run of this section, whose answer
        // comes after its event.
        function onEventReceived(topic) {
            if (topic === "packs" && root.visible) root.showNow();
        }
    }

    ColumnLayout {
        anchors.fill: parent
        visible: root.openName === "" && root.openPlugin === ""
        spacing: 8

        Text {
            Layout.fillWidth: true
            leftPadding: 2
            textFormat: Text.PlainText
            text: "What KaikiDE is put together from. A built-in part switches at once; a pack opens on what turning it off or removing it would do."
            color: root.kaiki.fg1
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
            wrapMode: Text.Wrap
        }

        SettingList {
            id: partList
            focus: true
            Layout.fillWidth: true
            Layout.fillHeight: true
            kaiki: root.kaiki
            model: root.rows
            onActivated: function(row) { root.pick(row); }
            onRemoveAsked: function(row) { root.askRemove(row); }
            onRemoveRequested: function(row) { root.askRemove(row); }
            delegate: PartsRow {
                required property int index

                kaiki: root.kaiki
                onClicked: {
                    partList.currentIndex = index;
                    partList.forceActiveFocus();
                    root.pick(modelData);
                }
            }
        }

        Text {
            Layout.fillWidth: true
            leftPadding: 2
            textFormat: Text.PlainText
            text: "Add or upgrade a pack in a terminal: kaiki pack apply <folder, archive or git URL>"
            color: root.kaiki.noteColor
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
            wrapMode: Text.Wrap
        }
    }

    PluginPage {
        id: pluginPage
        anchors.fill: parent
        visible: root.openPlugin !== ""
        kaiki: root.kaiki
        plugin: root.pluginNamed(root.openPlugin)
        onClosed: root.closePlugin()
        onPanelRequested: Quickshell.execDetached(["kaiki", "ui", "plugin:" + root.openPlugin])
        onTurned: function(on) { root.setPlugin({ enabled: on }, (plugin.title || plugin.name) + (on ? " is on" : " is off")); }
        onChanged: function(values) { root.setPlugin({ values: values }, "Saved"); }
    }

    ColumnLayout {
        anchors.fill: parent
        visible: root.openName !== ""
        spacing: 8

        RowLayout {
            Layout.fillWidth: true
            spacing: 12

            Text {
                Layout.fillWidth: true
                leftPadding: 2
                textFormat: Text.PlainText
                text: root.openName
                color: root.kaiki.fg0
                font.family: root.kaiki.fontUI
                font.pixelSize: 14
                font.bold: true
                elide: Text.ElideMiddle
            }
            // What else can be done with the pack. Each opens its own plan; only
            // the button under a plan, which names the pack, does anything.
            Repeater {
                model: root.otherActions === "" ? [] : root.otherActions.split(" ")
                SettingButton {
                    required property string modelData

                    kaiki: root.kaiki
                    label: root.verbs[modelData]
                    dim: root.running
                    onClicked: root.turnTo(modelData)
                }
            }
        }

        Text {
            Layout.fillWidth: true
            leftPadding: 2
            textFormat: Text.PlainText
            text: root.planLead
            color: root.kaiki.fg1
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
            wrapMode: Text.Wrap
        }

        SettingList {
            id: planList
            Layout.fillWidth: true
            Layout.fillHeight: true
            kaiki: root.kaiki
            model: root.planRows
            emptyText: root.refusal !== "" ? root.refusal.charAt(0).toUpperCase() + root.refusal.slice(1) + "\n\nIn a terminal: " + root.command : ""
            delegate: PackPlanRow {
                required property int index

                kaiki: root.kaiki
                onClicked: {
                    planList.currentIndex = index;
                    planList.forceActiveFocus();
                }
            }
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            SettingButton {
                id: backButton
                kaiki: root.kaiki
                label: "Back"
                onClicked: root.close()
            }
            Item { Layout.fillWidth: true }
            SettingButton {
                visible: !!root.plan && !root.plan.report.unchanged
                kaiki: root.kaiki
                label: root.verbs[root.action] + " " + root.shortName(root.openName)
                textColor: root.action === "remove" ? root.kaiki.err : root.kaiki.fg0
                dim: root.running
                onClicked: root.run()
            }
        }
    }
}
