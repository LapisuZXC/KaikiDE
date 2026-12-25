import QtQuick

// The base of a settings hub tab. It owns the keyboard: the arrows (or hjkl)
// move the focus between the tab's focus stops, found by where they are on
// screen, so a tab lays its controls out and gets the navigation for free.
// A focus stop is any visible, enabled item with `settingFocusable: true`.
FocusScope {
    id: section

    required property var kaiki
    // The settings hub: what it says of the section, and the way to others.
    required property var hub
    // The stable name of the tab; the hub selects tabs by it.
    property string sectionId: ""
    property string title: ""
    // The tab's keys, shown in the hub's status line.
    property string hint: ""
    // A text field has the keyboard: the hub keeps Tab and the digits off.
    property bool capturesKeys: false
    // A list is open over the section and uses every key.
    property bool listOpen: false
    // A number has the keyboard: the hub keeps the digits off.
    readonly property bool onNumber: {
        var it = section.Window.activeFocusItem;
        return !!it && it.settingIsNumber === true;
    }
    // Where the first arrow press lands; the first stop when unset.
    property Item entryItem: null
    readonly property string themeTag: kaiki.themeName || "this theme"
    // Where the tab's values come from: field name to { layer, file, theme },
    // the `sources` of the status reply the tab shows.
    property var sources: ({})
    // The source of the control that has the keyboard, in words, or "" when
    // it has none. A control names its field with `sourceKey`.
    readonly property string sourceHint: focusKey !== "" ? describeSource(sources ? sources[focusKey] : null) : ""
    // The field of the control that has the keyboard, or "".
    readonly property string focusKey: {
        for (var it = section.Window.activeFocusItem; it && it !== section; it = it.parent) {
            if (it.sourceKey) return it.sourceKey;
        }
        return "";
    }

    // What the hub's status line says of this section. A message that ends in
    // "..." is work under way, an error stays until the next message, and
    // anything else goes after a while.
    signal statusMessage(string msg, bool isError)
    onStatusMessage: function(msg, isError) { hub.setStatus(sectionId, msg, isError); }

    Component {
        id: scrollMark
        SettingScrollMark { kaiki: section.kaiki }
    }

    // Every pane and list that scrolls shows that it does. The mark is a child
    // of the view itself, not of its content, so it stays in place.
    function markPanes(root) {
        for (var i = 0; i < root.children.length; i++) {
            var it = root.children[i];
            if (it instanceof Flickable) scrollMark.createObject(it, { pane: it });
            else markPanes(it);
        }
    }
    Component.onCompleted: markPanes(section)

    // The tab's own keys; return true when the key was used.
    function handleKey(event) {
        return false;
    }

    // The user set this field: it is not the theme's value or the default.
    function overridden(key) {
        var src = sources ? sources[key] : null;
        return !!src && (src.layer === "user" || src.layer === "user-theme" || src.layer === "local");
    }

    // The same for any field of a group; `fields` are names of `sources`.
    function anyOverridden(fields) {
        return fields.some(function(key) { return overridden(key); });
    }

    function describeSource(src) {
        if (!src || !src.layer) return "";
        var file = src.file ? src.file.slice(src.file.lastIndexOf("/") + 1) : "";
        switch (src.layer) {
        case "user-theme": return "from " + file + " (your override for " + src.theme + ") · R: back to theme default";
        case "user": return "from " + file + " (yours, for every theme) · R: back to the default";
        case "local": return "from " + file + " (this machine only)";
        case "theme": return "from theme " + src.theme + (file ? " (" + file + ")" : " (built-in)");
        default: return "built-in default";
        }
    }

    // R on the setting in focus: `reset` gets its field when the user changed
    // it. Nothing else in the section is touched, whatever has the focus.
    function resetFocused(reset) {
        if (focusKey === "") section.statusMessage("R resets one setting: move onto it with the arrows first", false);
        else if (!overridden(focusKey)) section.statusMessage("Nothing to reset: this is not your change", false);
        else reset(focusKey);
    }

    // The name to show for the theme a reply was saved for; `shown` is the
    // name of the theme that was on screen when the call was made.
    function tagOf(themeId, shown) {
        if (!themeId) return shown;
        if (themeId === kaiki.themeId) return section.themeTag;
        var known = (kaiki.themes || []).filter(function(t) { return t.id === themeId; })[0];
        return known ? kaiki.nameOf(known) : themeId;
    }

    // Local paths of dropped or picked file URLs.
    function localPaths(urls) {
        var paths = [];
        for (var i = 0; i < (urls || []).length; i++) {
            var u = urls[i].toString();
            if (u.indexOf("file://") === 0) paths.push(decodeURIComponent(u.slice(7)));
            else if (u.indexOf("/") === 0) paths.push(u);
        }
        return paths;
    }

    function focusStops(root) {
        var out = [];
        function walk(it) {
            if (!it.visible) return;
            if (it.settingFocusable === true) {
                if (it.enabled) out.push(it);
                return;
            }
            for (var i = 0; i < it.children.length; i++) walk(it.children[i]);
        }
        walk(root);
        return out;
    }

    // The stops as lines, top to bottom and left to right. Two stops share a
    // line when they overlap vertically by half the shorter one, which keeps
    // a tall list beside a shorter one together and wrapped rows apart.
    function focusLines() {
        var boxes = focusStops(section).map(function(it) {
            var p = it.mapToItem(section, 0, 0);
            return { item: it, x: p.x, y: p.y, h: it.height, cx: p.x + it.width / 2 };
        });
        boxes.sort(function(a, b) { return a.y - b.y || a.x - b.x; });
        var lines = [];
        boxes.forEach(function(b) {
            var head = lines.length > 0 ? lines[lines.length - 1][0] : null;
            var overlap = head ? Math.min(head.y + head.h, b.y + b.h) - Math.max(head.y, b.y) : 0;
            if (head && overlap > Math.min(head.h, b.h) / 2) lines[lines.length - 1].push(b);
            else lines.push([b]);
        });
        lines.forEach(function(line) { line.sort(function(a, b) { return a.x - b.x; }); });
        return lines;
    }

    function moveFocus(dx, dy) {
        var lines = focusLines();
        if (lines.length === 0) return;
        var row = -1, col = -1;
        for (var r = 0; r < lines.length && row < 0; r++) {
            for (var c = 0; c < lines[r].length; c++) {
                if (lines[r][c].item.activeFocus) { row = r; col = c; break; }
            }
        }
        var target = null;
        if (row < 0) {
            var entry = section.entryItem ? focusStops(section.entryItem) : [];
            target = entry.length > 0 ? entry[0] : lines[0][0].item;
        } else if (dx !== 0) {
            var next = lines[row][col + dx];
            if (next) target = next.item;
        } else if (lines[row + dy]) {
            var from = lines[row][col];
            lines[row + dy].forEach(function(b) {
                if (!target || Math.abs(b.cx - from.cx) < Math.abs(target.cx - from.cx)) target = b;
            });
            target = target.item;
        }
        if (!target) return;
        target.forceActiveFocus();
        reveal(target);
    }

    // Scrolls the pane an item sits in until the item shows.
    function reveal(item) {
        for (var p = item.parent; p && p !== section; p = p.parent) {
            if (!(p instanceof Flickable)) continue;
            var top = item.mapToItem(p.contentItem, 0, 0).y;
            var maxY = Math.max(0, p.contentHeight - p.height);
            if (top < p.contentY) p.contentY = Math.max(0, top - 6);
            else if (top + item.height > p.contentY + p.height) p.contentY = Math.min(maxY, top + item.height + 6 - p.height);
            return;
        }
    }

    Keys.onPressed: function(event) {
        // The keys are plain letters: Ctrl + R is not Theme Default.
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return;
        // What reaches here from a text field is what the field did not
        // take: Up and Down leave it, the cursor keys at either end of the
        // text do not.
        var typing = section.capturesKeys;
        var key = section.kaiki.shortcutKey(event);
        // A tab reads `key` alone, so it needs to know nothing of layouts.
        var plain = { key: key, modifiers: event.modifiers, isAutoRepeat: event.isAutoRepeat };
        if (!typing && handleKey(plain)) {
            event.accepted = true;
            return;
        }
        var dx = 0, dy = 0;
        if (event.key === Qt.Key_Up || (!typing && key === Qt.Key_K)) dy = -1;
        else if (event.key === Qt.Key_Down || (!typing && key === Qt.Key_J)) dy = 1;
        else if (typing) return;
        else if (key === Qt.Key_Left || key === Qt.Key_H) dx = -1;
        else if (key === Qt.Key_Right || key === Qt.Key_L) dx = 1;
        else return;
        moveFocus(dx, dy);
        event.accepted = true;
    }
}
