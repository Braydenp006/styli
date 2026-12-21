import Foundation

// From AppSettings.kt, as a plain class (Compose's state holders are the app's). Left out: applyTo and captureFrom, which give
// a canvas (InkCanvasView, a screen) its settings and take its pens back. Colours are UInt32 here, as everywhere in StyliKit,
// and kept on disk as Kotlin's signed Int, so the file is the same.

/// The settings the Settings tab changes and the canvas follows. Levels run 0 off, 1 low, 2 medium, 3 high.
public final class AppSettings {
    public var pLines = 2 // penmanship: how forgiving to be about lines, shapes, and level and upright
    public var pShapes = 2
    public var pLevel = 2
    public var pHold = 1 // hold time index into [HOLD_MS]
    public var solid = false // selection outline: solid, or dashed
    public var gridScroll = true // scrolling over pages: locked to the grid, or seamless
    public var section = SettingsSection.penmanship // which group the Settings tab shows (the Trash screen links to one)
    // The pens: the ones to start with (set in Settings), and as last used. [pens] says which a note opens with.
    public var pens = 0 // 0 carry on from the last note, 1 each note keeps its own, 2 always the defaults
    public var defPenColor: UInt32 = 0xFF000000
    public var defPenWidth = 40
    public var defHighlighterColor: UInt32 = 0x99FFEB3B
    public var defHighlighterWidth = 400
    public var snapToPdfText = true // the highlighter takes in the words of a PDF page instead of drawing freely
    public var sidebar: [String] = SidebarItems.DEFAULT // what is on the tool rail, in order
    public var penSaved: [UInt32] = [] // colours kept for the pen
    public var highSaved: [UInt32] = [] // colours kept for the highlighter
    public var inkSlots: [UInt32] = RAIL_INKS // the three colours on the rail
    public var clipSamples = false // the test clips were added once
    public var penClick = PenAction.previous.ordinal // what a click of the pen's side button does (index into [PenAction])
    public var penHold = PenAction.none.ordinal // the tool the pen becomes while the button is held
    public var doubleTap = PenAction.undo.ordinal // what a double-tap on the page does (index into [PenAction])
    public var scribbleErase = true // a scribble with the pen rubs out what it crosses
    public var fingerDraw = 0 // drawing with a finger: 0 as the device suits (on for a phone, off for a tablet with a pen), 1 on, 2 off
    public var rail = 0 // where the tool rail sits: index into [RailSide]
    public var newTemplate = Paper.NEW_NOTE.rawValue // what a new note starts on (set from the page settings): paper style, size, orientation
    public var newPaper = PageSizes.Paper.allCases.firstIndex(of: .a4)!
    public var newLandscape = false
    public var newColor = 0 // the paper colour of a new note; 0 is the default (Kotlin's Int, kept as written)
    public var startFit = false // open every note at the top, fitted to the page, instead of where it was left
    public var dailyNotes = true // the plus button opens today's note, and holding the quick note button does too
    public var dailyKind = 0 // what today's note is: 0 like a quick note, 1 handwritten, 2 Markdown
    public var penColor: UInt32 = 0xFF000000
    public var penWidth = 40
    public var highlighterColor: UInt32 = 0x99FFEB3B
    public var highlighterWidth = 400
    public var scroll = 2 // how far a scroll carries on, index into [GLIDE]
    public var nexusPalette = 0 // the Nexus topic colours: index into [NexusPalette.ALL]
    public var nexusFade = 1 // how faint notes off a picked path are: index into [FADES]
    public var pathSuggestions = true // the Paths section offers suggested paths

    public init() {}

    private static func signed(_ c: UInt32) -> Int { Int(Int32(bitPattern: c)) }
    private static func int(_ v: Any?) -> Int? { (v as? Int).map { Int(Int32(truncatingIfNeeded: $0)) } } // Kotlin's (x as? Long)?.toInt()
    private static func colour(_ v: Any?) -> UInt32? { (v as? Int).map { UInt32(truncatingIfNeeded: $0) } }
    private static func colours(_ v: Any?) -> [UInt32]? { (v as? [Any?])?.compactMap { ($0 as? String).flatMap { Int32($0) }.map { UInt32(bitPattern: $0) } } }

    /// The values to keep on disk (the group the screen shows is not one of them).
    public func snapshot() -> JsonMap {
        let s = AppSettings.signed
        return ["pLines": pLines, "pShapes": pShapes, "pLevel": pLevel, "pHold": pHold, "solid": solid, "gridScroll": gridScroll, "scroll": scroll,
            "pens": pens, "defPenColor": s(defPenColor), "defPenWidth": defPenWidth, "defHighlighterColor": s(defHighlighterColor), "defHighlighterWidth": defHighlighterWidth, "snapPdf": snapToPdfText, "newTemplate": newTemplate, "newPaper": newPaper, "newLandscape": newLandscape, "newColor": newColor, "startFit": startFit, "dailyNotes": dailyNotes, "dailyKind": dailyKind, "rail": rail, "penClick": penClick, "penHold": penHold, "doubleTap": doubleTap, "scribbleErase": scribbleErase, "fingerDraw": fingerDraw, "sidebarV": 2, "inkSlots": inkSlots.map { String(s($0)) as Any? }, "clipSamples": clipSamples, "sidebar": sidebar.map { $0 as Any? }, "penSaved": penSaved.map { String(s($0)) as Any? }, "highSaved": highSaved.map { String(s($0)) as Any? },
            "penColor": s(penColor), "penWidth": penWidth, "highlighterColor": s(highlighterColor), "highlighterWidth": highlighterWidth, "nexusPalette": nexusPalette, "nexusFade": nexusFade, "pathSuggestions": pathSuggestions]
    }

    /// Takes back what [snapshot] made; a missing or out-of-range value keeps the default.
    public func restore(_ m: JsonMap) {
        let int = AppSettings.int, colour = AppSettings.colour
        func level(_ k: String, _ size: Int = 4) -> Int? { int(m[k]).flatMap { (0..<size).contains($0) ? $0 : nil } }
        func width(_ k: String) -> Int? { int(m[k]).flatMap { (1...4000).contains($0) ? $0 : nil } }
        if let x = level("pLines") { pLines = x }; if let x = level("pShapes") { pShapes = x }; if let x = level("pLevel") { pLevel = x }
        if let x = level("pHold") { pHold = x }; if let x = level("scroll") { scroll = x }
        if let x = level("nexusPalette", NexusPalette.ALL.count) { nexusPalette = x }
        if let x = level("nexusFade", AppSettings.FADES.count) { nexusFade = x }
        if let x = m["pathSuggestions"] as? Bool { pathSuggestions = x }
        if let x = level("pens", 3) { pens = x }; if let x = level("rail") { rail = x }
        if let x = level("penClick", PenAction.allCases.count) { penClick = x }
        if let h = level("penHold", PenAction.allCases.count) { penHold = PenAction.HOLD.contains(PenAction.allCases[h]) ? h : 0 }
        if let x = level("doubleTap", PenAction.allCases.count) { doubleTap = x }
        if let x = m["scribbleErase"] as? Bool { scribbleErase = x }
        if let x = level("fingerDraw", 3) { fingerDraw = x }
        if let x = AppSettings.colours(m["inkSlots"]), x.count == 3 { for i in 0...2 { inkSlots[i] = x[i] } }
        if let x = m["clipSamples"] as? Bool { clipSamples = x }
        if let x = m["sidebar"] as? [Any?] { sidebar = x.compactMap { $0 as? String }.filter { SidebarItems.def($0) != nil } }
        if (m["sidebarV"] as? Int ?? 0) < 2 && !sidebar.contains("lock") { sidebar.append("lock") } // the lock button arrived after the first layouts were saved
        if let x = AppSettings.colours(m["penSaved"]) { penSaved = Array(x.prefix(MAX_SAVED)) }
        if let x = AppSettings.colours(m["highSaved"]) { highSaved = Array(x.prefix(MAX_SAVED)) }
        if let x = m["startFit"] as? Bool { startFit = x }
        if let x = m["dailyNotes"] as? Bool { dailyNotes = x }; if let x = int(m["dailyKind"]), (0...2).contains(x) { dailyKind = x }
        if let n = int(m["newTemplate"]), Paper.STYLES.contains(where: { $0.rawValue == n }) { newTemplate = n }
        if let x = level("newPaper", PageSizes.Paper.allCases.count) { newPaper = x }; if let x = m["newLandscape"] as? Bool { newLandscape = x }; if let x = int(m["newColor"]) { newColor = x }
        if let x = m["snapPdf"] as? Bool { snapToPdfText = x }
        if let x = colour(m["defPenColor"]) { defPenColor = x }; if let x = colour(m["defHighlighterColor"]) { defHighlighterColor = x }
        if let x = width("defPenWidth") { defPenWidth = x }
        if let x = width("defHighlighterWidth") { defHighlighterWidth = x }
        if let x = colour(m["penColor"]) { penColor = x }; if let x = colour(m["highlighterColor"]) { highlighterColor = x }
        if let x = width("penWidth") { penWidth = x }
        if let x = width("highlighterWidth") { highlighterWidth = x }
        if let x = m["solid"] as? Bool { solid = x }; if let x = m["gridScroll"] as? Bool { gridScroll = x }
    }

    public func penmanship() -> ShapeGeometry.Settings {
        ShapeGeometry.Settings(lines: AppSettings.STRENGTH[pLines], shapes: AppSettings.STRENGTH[pShapes], level: AppSettings.STRENGTH[pLevel], holdMs: AppSettings.HOLD_MS[pHold])
    }

    public static let STRENGTH: [Float] = [0, 0.25, 1, 2.5]
    public static let HOLD_MS = [300, 500, 800, 1200]
    public static let GLIDE: [Double] = [0.0, 0.5, 1.0, 2.0]
    public static let LEVELS = ["Off", "Low", "Medium", "High"]
    /// Whether a finger draws ([fingerDraw]): as chosen, else on for a phone and off for a tablet, which has a pen.
    public func fingerDraws(phone: Bool) -> Bool { fingerDraw == 0 ? phone : fingerDraw == 1 }
    /// How faint notes and links off a picked path are drawn, by [nexusFade]: their opacity, and the words Settings shows.
    public static let FADES: [Double] = [0.35, 0.15, 0.05]
    public static let FADE_NAMES = ["A little", "Faint", "Almost hidden"]
}
