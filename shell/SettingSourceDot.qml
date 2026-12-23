import QtQuick

// The mark of a setting the user changed: its value comes from the user's
// own file, not from the theme or the built-in default. One accent dot and
// nothing else, so a tab with no overrides looks as it always did.
Rectangle {
    required property var kaiki
    // The dot sits on the accent fill of a lit button.
    property bool onAccent: false

    width: 6
    height: 6
    radius: 3
    color: onAccent ? kaiki.accent1Fg : kaiki.accent1
}
