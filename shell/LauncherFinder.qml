import QtQuick

// What the launcher finds for what is typed, and which line it greets with.
QtObject {
    id: finder

    readonly property string cyrillic: "йцукенгшщзхъфывапролджэячсмитьбюё"
    readonly property string latin: "qwertyuiop[]asdfghjkl;'zxcvbnm,.`"

    // The same keys on the other layout: whoever types "ашкуащч" has the
    // Russian layout on and means Firefox.
    function swapped(text, from, to) {
        return Array.from(text).map(function(c) {
            let i = from.indexOf(c);
            return i >= 0 ? to[i] : c;
        }).join("");
    }

    function startsWord(text, at) {
        return at === 0 || " \n-_.".indexOf(text[at - 1]) >= 0;
    }

    // How well an application fits: 0 its name starts with the text, 1 a word
    // of the name does, 2 the name holds it, 3 something else said about it
    // starts with it; -1 not at all.
    function rank(app, text) {
        let name = app.name.toLowerCase(), at = name.indexOf(text);
        if (at === 0) return 0;
        for (let n = at; n >= 0; n = name.indexOf(text, n + 1)) if (startsWord(name, n)) return 1;
        if (at > 0) return 2;
        // Two letters start a word of half the descriptions.
        if (text.length < 3) return -1;
        for (let w = app.words.indexOf(text); w >= 0; w = app.words.indexOf(text, w + 1)) if (startsWord(app.words, w)) return 3;
        return -1;
    }

    // Indexes of the applications that fit, the best first; within a rank
    // they keep the launcher's order.
    function find(apps, query) {
        let typed = query.trim().toLowerCase(), ranks = [[], [], [], []];
        let texts = [typed, swapped(typed, cyrillic, latin), swapped(typed, latin, cyrillic)];
        apps.forEach(function(app, i) {
            let fits = texts.map(function(t) { return rank(app, t); }).filter(function(r) { return r >= 0; });
            if (fits.length > 0) ranks[Math.min.apply(null, fits)].push(i);
        });
        let starts = ranks[0].concat(ranks[1]);
        // Two letters are inside half the names, too; they count there only
        // when nothing starts with them.
        return typed.length < 3 && starts.length > 0 ? starts : starts.concat(ranks[2], ranks[3]);
    }

    // Draws a branch by weight and a line of it, the first one more often than
    // not, and not the line shown last time.
    function pickLine(branches, last) {
        let total = branches.reduce(function(sum, b) { return sum + b.weight; }, 0), line = "";
        for (let tries = 0; tries < 8 && (line === "" || line === last); tries++) {
            let at = Math.random() * total, branch = branches[0];
            for (let i = 0; i < branches.length; i++) {
                at -= branches[i].weight;
                if (at < 0) { branch = branches[i]; break; }
            }
            if (!branch) return "";
            let usual = branch.lines.length === 1 || Math.random() < 0.6;
            line = branch.lines[usual ? 0 : 1 + Math.floor(Math.random() * (branch.lines.length - 1))];
        }
        return line;
    }
}
