import QtQuick

// What fills the slots of the shell: the windows and the settings sections of
// the parts that are on. Which files there are comes with the shell
// (PartsCatalog.qml), so a kaikid of another version cannot name one it lacks;
// kaikid says only what is off. Until it does, and without it, all is on.
QtObject {
    id: slots

    required property var kaiki
    readonly property PartsCatalog catalog: PartsCatalog {}

    // Every section in the order of the hub's column, as { id, title, source, part }.
    // The list never changes, so a switch rebuilds no section but its own.
    readonly property var sections: {
        var out = [];
        catalog.parts.forEach(function(p) {
            p.sections.forEach(function(s) { out.push({ id: s.id, title: s.title, source: s.source, part: p.id }); });
        });
        return out;
    }

    // Name to { title, mark, width, height, source }, of the parts that are on.
    readonly property var panels: {
        var out = {};
        catalog.parts.forEach(function(p) {
            if (slots.isOn(p.id)) p.panels.forEach(function(w) { out[w.name] = w; });
        });
        return out;
    }

    function isOn(part) {
        return kaiki.features.every(function(f) { return f.id !== part || f.enabled; });
    }

    // The part that brings a section, as people know it.
    function sectionOwner(id) {
        var s = sections.filter(function(s) { return s.id === id; })[0];
        var f = s ? kaiki.features.filter(function(f) { return f.id === s.part; })[0] : null;
        return f ? f.title : "";
    }
}
