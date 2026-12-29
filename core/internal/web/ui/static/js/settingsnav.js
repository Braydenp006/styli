// The list of sections beside Settings, in the apps' groups and with their icons (SettingsScreen.swift). A section that
// only a desktop has goes with its nearest neighbours; one the page doesn't show is left out of the list.
// shared: it changes the whole atrium. words: what a search finds it by, beyond its name.
const s = (title, icon, words, shared = false) => ({ title, icon, words, shared });

export const SECTIONS = [
  { group: "Appearance & Writing", items: [
    s("Look and feel", "M12 3a9 9 0 100 18c1.1 0 1.5-.8 1.5-1.6 0-.9-.7-1.3-.7-2.1 0-.9.7-1.5 1.6-1.5H17a4 4 0 004-4c0-4.4-4-8.8-9-8.8zM7.5 11.5h.01M9.5 7.5h.01M14.5 7h.01M17 10.5h.01", "theme dark light colour color scheme appearance"),
    s("Markdown editor", "M14 4l6 6-8.5 8.5a3 3 0 01-4.2 0l-1.8-1.8a3 3 0 010-4.2zM5.5 18.5L3 21", "vim font text size width tab wrap line numbers spelling writing"),
    s("Keyboard shortcuts", "M3 7h18v10H3zM6.5 10.5h.01M10 10.5h.01M13.5 10.5h.01M17 10.5h.01M8 14h8", "keys hotkeys commands"),
  ] },
  { group: "Workspace", items: [
    s("Nexus", "M10.8 8.2L7.2 15M13.2 8.2l3.6 6.8M8.5 17.5h7M14.5 6a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0zM8.5 17.5a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0zM20.5 17.5a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0z", "map palette paths fade suggested suggestions graph"),
    s("This Atrium", "M3 9l9-5 9 5zM5.5 9v9M9.8 9v9M14.2 9v9M18.5 9v9M3 20.5h18", "name home server", true),
    s("Trash", "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6", "deleted empty keep days", true),
    s("Version history", "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM12 7v5l3.5 2", "older versions limits restore", true),
  ] },
  { group: "Data & Storage", items: [
    s("Import notes", "M12 4v11M7 10l5 5 5-5M5 20h14", "notability goodnotes samsung notes evernote notion obsidian apple notes zip pdf"),
    s("Storage", "M3 13l3-7h12l3 7v5H3zM3 13h18M7 15.5h.01", "space keep limit cleanup online"),
    s("Devices", "M4.5 11a7.5 7.5 0 0113.4-4.2L20 9M20 4v5h-5M19.5 13a7.5 7.5 0 01-13.4 4.2L4 15M4 20v-5h5", "pair sync phone tablet laptop magic words", true),
    s("Browsers", "M4 5h16v14H4zM4 9h16M6.5 7h.01M9 7h.01", "sign in link password", true),
    s("Change atrium", "M4 8h13M13 4l4 4-4 4M20 16H7M11 12l-4 4 4 4", "handover move computer", true),
    s("This device", "M4 5h16v11H4zM9 20h6M12 16v4", "name trash days"),
  ] },
  { group: "System & AI", items: [
    s("AI", "M10 3l1.6 4.4L16 9l-4.4 1.6L10 15l-1.6-4.4L4 9l4.4-1.6zM18 13l.8 2.2L21 16l-2.2.8L18 19l-.8-2.2L15 16l2.2-.8z", "reader model ollama handwriting conversion filing linking pdf presets", true),
    s("Desktop app", "M4 6h16v12H4zM4 9.5h16M9.5 18v2.5M14.5 18v2.5M7.5 20.5h9", "background window close sign in start update version"),
    s("Atrium lock", "M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 017 0v3", "password window timer"),
    s("Time check", "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM12 6.5V12h4", "clock ntp server", true),
    s("Sign-in attempts", "M12 3l7 3v5.5c0 4.2-2.8 7.6-7 9.5-4.2-1.9-7-5.3-7-9.5V6zM9 12l2.2 2.2L15.5 10", "password wrong tries security", true),
    s("Changes from devices", "M12 3l7 3v5.5c0 4.2-2.8 7.6-7 9.5-4.2-1.9-7-5.3-7-9.5V6zM12 9v4M12 16h.01", "password security", true),
    s("Accessibility", "M12 4.5h.01M5 8.5l7 1.5 7-1.5M12 10v4.5M12 14.5L9 20M12 14.5l3 5.5", "motion contrast outlines reduce animation"),
  ] },
  { group: "Help & About", items: [
    s("About", "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM12 11v6M12 7.5h.01", "help tour replay getting started licences privacy legal"),
    s("For developers", "M8 7l-5 5 5 5M16 7l5 5-5 5M14 4l-4 16", "preview cards update milestone crash empty welcome tour first start"),
  ] },
];

/** Whether a section answers a search: every word is in its name or its words. */
export const sectionFits = (it, query) => query.toLowerCase().split(/\s+/).every((w) => (it.title + " " + it.words).toLowerCase().includes(w));
