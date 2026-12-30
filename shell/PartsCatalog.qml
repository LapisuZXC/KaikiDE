import QtQml

// Written by "make shell-parts" from internal/feature/registry.go; do not edit.
// The parts of KaikiDE with the windows and settings sections each one brings.
QtObject {
    readonly property var parts: [
        {
            "id": "themes",
            "panels": [
                {
                    "name": "theme",
                    "title": "Theme Selector",
                    "width": 480,
                    "height": 440,
                    "source": "ThemePanel.qml"
                }
            ],
            "sections": [
                {
                    "id": "wallpapers",
                    "title": "Wallpapers",
                    "source": "WallpapersTab.qml"
                },
                {
                    "id": "animations",
                    "title": "Animations",
                    "source": "AnimationsTab.qml"
                },
                {
                    "id": "clock",
                    "title": "Clock \u0026 Overlay",
                    "source": "ClockTab.qml"
                },
                {
                    "id": "fonts",
                    "title": "Fonts",
                    "source": "FontsTab.qml"
                }
            ]
        },
        {
            "id": "desktop",
            "panels": [],
            "sections": [
                {
                    "id": "desktop",
                    "title": "Desktop",
                    "source": "DesktopTab.qml"
                }
            ]
        },
        {
            "id": "notifications",
            "panels": [],
            "sections": [
                {
                    "id": "notifications",
                    "title": "Notifications",
                    "source": "NotificationsTab.qml"
                }
            ]
        },
        {
            "id": "sounds",
            "panels": [],
            "sections": [
                {
                    "id": "sounds",
                    "title": "Sounds",
                    "source": "SoundsTab.qml"
                }
            ]
        },
        {
            "id": "calendar",
            "panels": [
                {
                    "name": "calendar",
                    "title": "Calendar \u0026 Pomodoro",
                    "width": 840,
                    "height": 520,
                    "source": "CalendarPanel.qml"
                }
            ],
            "sections": [
                {
                    "id": "calendar",
                    "title": "Calendar",
                    "source": "CalendarTab.qml"
                }
            ]
        },
        {
            "id": "clipboard",
            "panels": [
                {
                    "name": "clip",
                    "title": "Clipboard History",
                    "width": 680,
                    "height": 460,
                    "source": "ClipPanel.qml"
                }
            ],
            "sections": []
        },
        {
            "id": "apps-hub",
            "panels": [],
            "sections": []
        },
        {
            "id": "keybinds",
            "panels": [
                {
                    "name": "keybinds",
                    "title": "Keybind Reference",
                    "mark": "早見表",
                    "width": 1040,
                    "height": 736,
                    "source": "KeybindsPanel.qml"
                }
            ],
            "sections": []
        },
        {
            "id": "settings",
            "panels": [
                {
                    "name": "settings",
                    "title": "Settings",
                    "mark": "設定",
                    "width": 900,
                    "height": 620,
                    "source": "SettingsHub.qml"
                }
            ],
            "sections": [
                {
                    "id": "files",
                    "title": "Files",
                    "source": "FilesTab.qml"
                },
                {
                    "id": "parts",
                    "title": "Parts",
                    "source": "PartsTab.qml"
                }
            ]
        }
    ]
}
