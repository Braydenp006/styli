// Untested: written on Linux from ToolRail.kt, PenButton.kt and MainActivity.kt (the rail and its popouts); not compiled until it is built on a Mac.
import StyliKit
import SwiftUI
import UIKit

/// Where the tool rail sits (a setting; left is the default). On a compact width (iPhone) it is always a bottom bar.
enum RailSide: Int, CaseIterable {
    case left, right, top, bottom
    var label: String { ["Left", "Right", "Top", "Bottom"][rawValue] }
    var vertical: Bool { self == .left || self == .right }
}

// MARK: The tools

extension InkCanvasView.Tool {
    /// StyliKit's InkTool (Kotlin's names, as view.json keeps them) and the canvas's own enum are the same sixteen tools.
    init(_ t: InkTool) {
        switch t {
        case .pen: self = .pen; case .highlighter: self = .highlighter; case .eraserStroke: self = .eraserStroke; case .eraserPart: self = .eraserPart
        case .lasso: self = .lasso; case .line: self = .line; case .lineHighlighter: self = .lineHighlighter; case .dotted: self = .dotted
        case .lineDotted: self = .lineDotted; case .laser: self = .laser; case .text: self = .text; case .table: self = .table
        case .shape: self = .shape; case .bucket: self = .bucket; case .connector: self = .connector; case .chart: self = .chart
        }
    }

    var ink: InkTool {
        switch self {
        case .pen: return .pen; case .highlighter: return .highlighter; case .eraserStroke: return .eraserStroke; case .eraserPart: return .eraserPart
        case .lasso: return .lasso; case .line: return .line; case .lineHighlighter: return .lineHighlighter; case .dotted: return .dotted
        case .lineDotted: return .lineDotted; case .laser: return .laser; case .text: return .text; case .table: return .table
        case .shape: return .shape; case .bucket: return .bucket; case .connector: return .connector; case .chart: return .chart
        }
    }

    static var allTools: [InkCanvasView.Tool] { InkTool.allCases.map(InkCanvasView.Tool.init) }
}

/// The rail icon of each tool.
func toolIcon(_ t: InkCanvasView.Tool) -> String {
    switch t {
    case .pen: return Icons24.PEN; case .highlighter: return Icons24.HIGHLIGHTER; case .eraserStroke: return MoreIcons.eraserWhole
    case .eraserPart: return Icons24.ERASER; case .lasso: return Icons24.LASSO; case .line: return Icons24.LINE
    case .lineHighlighter: return MoreIcons.lineHighlighter; case .dotted: return MoreIcons.dottedPen; case .lineDotted: return MoreIcons.dottedLine
    case .laser: return Icons24.LASER; case .text: return Icons24.TEXT; case .table: return Icons24.TABLE; case .shape: return Icons24.SHAPE
    case .bucket: return Icons24.BUCKET; case .connector: return Icons24.CONNECTOR; case .chart: return Icons24.CHART
    }
}

func toolLabel(_ t: InkCanvasView.Tool) -> String {
    switch t {
    case .pen: return "Pen"; case .highlighter: return "Highlighter"; case .eraserStroke: return "Whole eraser"; case .eraserPart: return "Part eraser"
    case .lasso: return "Lasso"; case .line: return "Line"; case .lineHighlighter: return "Line marker"; case .dotted: return "Dotted pen"
    case .lineDotted: return "Dotted line"; case .laser: return "Laser"; case .text: return "Text"; case .table: return "Table"
    case .shape: return "Shape"; case .bucket: return "Bucket"; case .connector: return "Connector"; case .chart: return "Chart"
    }
}

func eraseLabel(_ e: EraseOnly) -> String {
    switch e {
    case .all: return "Everything"; case .ink: return "Ink"; case .highlights: return "Highlights"; case .lines: return "Straight lines"
    case .textBoxes: return "Text boxes"; case .shapes: return "Shapes"; case .connectors: return "Connectors"; case .tables: return "Tables"; case .fills: return "Fills"
    }
}

/// The tools behind each rail button: the first is chosen by a tap, the others from its popout.
let TOOL_GROUPS: [String: [InkCanvasView.Tool]] = [
    "pen": [.pen, .dotted], "highlighter": [.highlighter, .lineHighlighter], "eraser": [.eraserPart, .eraserStroke], "line": [.line, .lineDotted],
    "lasso": [.lasso], "text": [.text], "shape": [.shape], "table": [.table], "connector": [.connector], "bucket": [.bucket], "chart": [.chart], "laser": [.laser],
]
private let NO_POPOUT: Set<String> = ["chart", "laser"]

// MARK: What the rail knows

/// The rail's state (MainActivity.kt's remembered values around the rail): which popout is open, the pens as last set, and
/// the tools' options. The canvas is changed through `controller`; the Settings hold what is kept.
@MainActor
final class RailState: ObservableObject {
    @Published var open: String? // the popout showing, by its rail key
    @Published private(set) var tick = 0 // AppSettings is a plain class: drawn again when it changes
    @Published var ink: UInt32 = 0xFF00_0000
    @Published var hlInk: UInt32 = 0x99FF_EB3B
    @Published var penW = 40
    @Published var hlW = 400
    @Published var angleOn = false
    @Published var erasing: Set<EraseOnly> = []
    @Published var preset = ShapePreset.rectangle
    @Published var tRows = 3
    @Published var tCols = 3
    @Published var viewLocked = false
    @Published var textColor: UInt32 = 0
    @Published var textHighlight: UInt32 = 0
    @Published var picking = 0 // 0 none, 1 text colour, 2 highlight, 3 table lines, 4 table fill, 5 shape outline, 7 bucket, 10 selected highlights
    @Published var tColor: UInt32 = 0
    @Published var tFill: UInt32 = 0
    @Published var sColor: UInt32 = 0
    @Published var bColor: UInt32 = 0x99FF_EB3B
    @Published var rulerUnits = RulerUnits.metric
    @Published var route = Route.straight
    @Published var connectAuto = false
    @Published var startHead = Arrowhead.none
    @Published var endHead = Arrowhead.filled
    @Published var tableDialog = false
    @Published var pageSettings = false // the page settings window, from the note menu
    var shelf: ClipShelf? // the saved clips (LibraryModel's), given to the canvas
    var noPictures = false // the cover editor: a cover is one file on its own, so no pictures go on it
    @Published var naming: Clip? // a clip being named, just saved or to rename
    @Published var nameText = ""

    let settings: AppSettings
    let controller: CanvasController

    /// The rail of `file`: its canvas gets the Settings when it is made.
    init(settings: AppSettings, file: NoteFile) {
        self.settings = settings
        controller = CanvasController(tool: NoteView.tool(file.view).map(InkCanvasView.Tool.init) ?? .pen) // the tool this note was left on
        controller.onPencilTap = { [weak self] in self?.pencilTap() ?? false }
        controller.onMake = { [weak self] c in self?.setUp(c, file) }
        open = UserDefaults.standard.string(forKey: "styliPop") // the screenshots open a popout by name
        pageSettings = UserDefaults.standard.bool(forKey: "styliPageSettings")
    }

    func bump() { tick += 1 }

    /// The note menu's Scrolling choices (MainActivity.kt's pageMenu); they are the Settings' own, so they stay for next time.
    func setGridScroll(_ on: Bool) { settings.gridScroll = on; controller.with { $0.scrollMode = on ? .grid : .seamless }; bump() }
    func nextGlide() { settings.scroll = (settings.scroll + 1) % AppSettings.GLIDE.count; let g = AppSettings.GLIDE[settings.scroll]; controller.with { $0.scrollIntensity = g }; bump() }
    func setOutline(_ solid: Bool) { settings.solid = solid; controller.with { $0.solidOutline = solid }; bump() }

    /// A binding to one of the Settings' colour lists.
    func list(_ key: ReferenceWritableKeyPath<AppSettings, [UInt32]>) -> Binding<[UInt32]> {
        Binding(get: { self.settings[keyPath: key] }, set: { self.settings[keyPath: key] = $0; self.bump() })
    }

    func choose(_ t: InkCanvasView.Tool) {
        controller.tool = t
        if t == .table { tableDialog = true } // ask for the rows and columns first
    }

    /// What the colour picker opened as `code` offers (MainActivity.kt's picking dialog): its title, swatches, the one chosen, and
    /// whether the empty swatch is the default ink ("A") rather than "none".
    func palette(_ code: Int) -> (title: String, colours: [UInt32], chosen: UInt32, text: Bool) {
        switch code {
        case 1: return ("Text colour", TEXT_COLOURS, textColor, true)
        case 2: return ("Highlight", HIGHLIGHTS, textHighlight, false)
        case 3: return ("Lines colour", TEXT_COLOURS, tColor, true)
        case 4: return ("Fill colour", FILLS, tFill, false)
        case 5: return ("Outline colour", TEXT_COLOURS, sColor, true)
        case 7: return ("Fill colour", FILLS, bColor, false)
        default:
            return ("Highlight colour", Array(HIGHLIGHTS.dropFirst()), controller.read { $0.selectedHighlightColor() } ?? 0, false)
        }
    }

    /// Gives the colour to whatever the picker was opened for.
    func applyColour(_ code: Int, _ c: UInt32) {
        switch code {
        case 1, 2:
            if code == 1 { textColor = c } else { textHighlight = c }
            let (t, h) = (textColor, textHighlight)
            controller.with { $0.setTextStyle(t, h) }
        case 3: tColor = c; controller.with { $0.setTableStyle(c, nil, nil) }
        case 4: tFill = c; controller.with { $0.setTableStyle(nil, c, nil) }
        case 5: sColor = c; controller.with { $0.setShapeStyle(c, nil, nil, nil) }
        case 7: bColor = c; controller.with { $0.bucketColor = c }
        default: controller.with { $0.recolorSelectedHighlights((c & 0xFF_FFFF) | 0x9900_0000) } // see-through, so the words show
        }
    }

    /// Saves the selection as a clip, then asks for its name (MainActivity.kt's "Save clip").
    func saveClip() {
        var made: Clip?
        controller.with { made = $0.saveSelection() }
        if let c = made { naming = c; nameText = c.name }
    }

    /// The Eyedropper chip: the popout closes and the next touch on the page picks a colour for `take`.
    func eyedrop(_ take: @escaping (UInt32) -> Void) {
        open = nil
        controller.with { $0.startEyedropper(take) }
    }

    func setInk(_ highlight: Bool, _ argb: UInt32) {
        if highlight {
            hlInk = (argb & 0xFF_FFFF) | 0x9900_0000 // see-through, so the writing shows
            let c = hlInk
            controller.with { $0.highlighterColor = c }
        } else {
            ink = argb
            controller.with { $0.penColor = argb }
        }
    }

    /// A tool button: another tool is chosen; the one already chosen opens (or closes) its popout.
    func toolButton(_ key: String) {
        guard let group = TOOL_GROUPS[key] else { return }
        if group.contains(controller.tool) && !NO_POPOUT.contains(key) { open = open == key ? nil : key } else {
            if !group.contains(controller.tool) { choose(group[0]) }
            open = key == "shape" ? key : nil // the shape tool asks which shape at once
        }
    }

    /// The pen's side button, here Apple Pencil's double-tap (PenButton.kt): what the Settings chose for a click. False leaves
    /// "previous tool" to the canvas, which also follows the system's own double-tap setting.
    /// shortcut: holding the side button (penHold) has no Apple Pencil match; Pencil Pro's squeeze could be mapped to it.
    func pencilTap() -> Bool {
        let all = PenAction.allCases
        let a = all.indices.contains(settings.penClick) ? all[settings.penClick] : .previous
        switch a {
        case .none: return true
        case .previous: return false
        case .undo: controller.undo(); return true
        case .redo: controller.redo(); return true
        default:
            guard let t = a.tool.map(InkCanvasView.Tool.init) else { return true }
            choose(t); return true
        }
    }

    /// Gives a canvas the Settings (AppSettings.kt's applyTo): penmanship, outline, the pens a note opens with, where it was left.
    func setUp(_ c: InkCanvasView, _ file: NoteFile) {
        let s = settings
        if let shelf { c.shelf = shelf }
        c.allowPictures = !noPictures
        c.penmanship = s.penmanship()
        c.solidOutline = s.solid
        c.scrollMode = s.gridScroll ? .grid : .seamless
        c.scrollIntensity = AppSettings.GLIDE[s.scroll]
        let own = s.pens == 1 ? file.view : nil
        func mine(_ k: String) -> Int? { own?[k] as? Int }
        func colour(_ k: String) -> UInt32? { mine(k).map { UInt32(truncatingIfNeeded: $0) } }
        if s.pens == 2 || (s.pens == 1 && own == nil) {
            c.penColor = s.defPenColor; c.penWidth = s.defPenWidth; c.highlighterColor = s.defHighlighterColor; c.highlighterWidth = s.defHighlighterWidth
        } else if s.pens == 1 {
            c.penColor = colour("penColor") ?? s.defPenColor; c.penWidth = mine("penWidth") ?? s.defPenWidth
            c.highlighterColor = colour("highlighterColor") ?? s.defHighlighterColor; c.highlighterWidth = mine("highlighterWidth") ?? s.defHighlighterWidth
        } else {
            c.penColor = s.penColor; c.penWidth = s.penWidth; c.highlighterColor = s.highlighterColor; c.highlighterWidth = s.highlighterWidth
        }
        if !s.startFit { c.startView = NoteView.view(file.view) }
        ink = c.penColor; hlInk = c.highlighterColor; penW = c.penWidth; hlW = c.highlighterWidth
        c.tableRows = tRows; c.tableCols = tCols
        c.snapToText = s.snapToPdfText
    }

    /// Takes the pens and the note's view back from the canvas (AppSettings.captureFrom and NoteView.capture), so they are kept.
    func keep(_ file: NoteFile) {
        controller.with { c in
            settings.penColor = c.penColor; settings.penWidth = c.penWidth; settings.highlighterColor = c.highlighterColor; settings.highlighterWidth = c.highlighterWidth
            var m: JsonMap = ["tool": c.tool.ink.rawValue]
            if let v = c.viewState() { m.put("zoom", Int((v.zoom * 1000).rounded())); m.put("left", Int(v.left.rounded())); m.put("top", Int(v.top.rounded())) }
            func signed(_ x: UInt32) -> Int { Int(Int32(bitPattern: x)) } // kept as Kotlin's Int
            m.put("penColor", signed(c.penColor)); m.put("penWidth", c.penWidth); m.put("highlighterColor", signed(c.highlighterColor)); m.put("highlighterWidth", c.highlighterWidth)
            file.view = m
            if ink != c.penColor { ink = c.penColor }
            if hlInk != c.highlighterColor { hlInk = c.highlighterColor }
            if penW != c.penWidth { penW = c.penWidth }
            if hlW != c.highlighterWidth { hlW = c.highlighterWidth }
        }
    }
}

// MARK: The rail

/// Where each rail button is, so a popout can come out of its own button.
struct RailAnchors: PreferenceKey {
    static var defaultValue: [String: Anchor<CGRect>] = [:]
    static func reduce(value: inout [String: Anchor<CGRect>], nextValue: () -> [String: Anchor<CGRect>]) { value.merge(nextValue()) { $1 } }
}

/// The tool rail: a docked bar along one edge of the page, centred, and scrolling if it does not fit.
struct ToolRail: View {
    @ObservedObject var rail: RailState
    @ObservedObject var controller: CanvasController
    let side: RailSide

    var body: some View {
        _ = rail.tick
        let v = side.vertical
        let keys = Array(rail.settings.sidebar.enumerated())
        let stack = Group {
            if v {
                VStack(spacing: 0) { ForEach(keys, id: \.offset) { entry($0.element) } }
            } else {
                HStack(spacing: 0) { ForEach(keys, id: \.offset) { entry($0.element) } }
            }
        }
        .padding(.horizontal, 8)
        .padding(.vertical, v ? 8 : 1) // a top or bottom toolbar stays thin: its buttons are shorter than elsewhere too
        .environment(\.iconBtnHeight, v ? StySize.touch : 34)
        return ViewThatFits(in: v ? .vertical : .horizontal) {
            stack
            ScrollView(v ? .vertical : .horizontal, showsIndicators: false) { stack }
        }
        .frame(maxWidth: v ? nil : .infinity, maxHeight: v ? .infinity : nil)
        .background(Sty.surface.ignoresSafeArea(edges: v ? .bottom : [])) // a side rail's colour runs under the home bar, its buttons do not
        .overlay(alignment: edge) {
            Rectangle().fill(Sty.border).frame(width: v ? 1 : nil, height: v ? nil : 1)
        }
    }

    /// The hairline is on the side facing the page.
    private var edge: Alignment {
        switch side { case .left: return .trailing; case .right: return .leading; case .top: return .bottom; case .bottom: return .top }
    }

    @ViewBuilder private func entry(_ key: String) -> some View {
        let tool = controller.tool
        if key == "sep" {
            Rectangle().fill(Sty.border).frame(width: side.vertical ? 28 : 1, height: side.vertical ? 1 : 20).padding(6)
        } else if key == "gap" {
            Color.clear.frame(width: side.vertical ? 1 : 28, height: side.vertical ? 28 : 1)
        } else if let d = SidebarItems.def(key) {
            if let group = TOOL_GROUPS[key] {
                button(key, d.label, d.icon, chosen: group.contains(tool)) { rail.toolButton(key) }
            } else if key.hasPrefix("ink"), let i = Int(key.dropFirst(3)), rail.settings.inkSlots.indices.contains(i) {
                let c = rail.settings.inkSlots[i]
                // Tap one to use it; tap the one in use to change what colour it is.
                IconBtn(label: "Ink colour (tap the chosen one to change it)", chosen: rail.ink == c, action: {
                    if rail.ink == c { rail.open = rail.open == key ? nil : key } else {
                        rail.setInk(false, c)
                        if tool == .highlighter { rail.setInk(true, c) }
                        rail.open = nil
                    }
                }) {
                    Circle().fill(Color(argb: c)).frame(width: 20, height: 20).overlay { Circle().strokeBorder(Sty.inkMuted, lineWidth: 1) }
                }
                .anchorPreference(key: RailAnchors.self, value: .bounds) { [key: $0] }
            } else {
                switch key {
                case "undo": button(key, d.label, d.icon, chosen: false) { controller.undo() }
                case "redo": button(key, d.label, d.icon, chosen: false) { controller.redo() }
                case "lock":
                    button(key, d.label, d.icon, chosen: rail.viewLocked) {
                        rail.viewLocked.toggle()
                        let on = rail.viewLocked
                        controller.with { $0.viewLocked = on }
                    }
                case "more":
                    button(key, d.label, d.icon, chosen: rail.open == key || ([.table, .shape, .bucket, .connector, .chart, .laser] as [InkCanvasView.Tool]).contains(tool)) { rail.open = rail.open == key ? nil : key }
                case "assist":
                    button(key, d.label, d.icon, chosen: rail.open == key) { rail.open = rail.open == key ? nil : key }
                case "clip":
                    button(key, d.label, d.icon, chosen: rail.open == key) { rail.open = rail.open == key ? nil : key }
                case "ruler":
                    button(key, d.label, d.icon, chosen: rail.open == key || controller.rulerShown) { rail.open = rail.open == key ? nil : key }
                default:
                    // shortcut: "image" needs the photo picker on the rail (Add in the header has it), not ported yet.
                    EmptyView()
                }
            }
        }
    }

    private func button(_ key: String, _ label: String, _ icon: String, chosen: Bool, _ action: @escaping () -> Void) -> some View {
        IconBtn(label, icon, chosen: chosen, action: action)
            .anchorPreference(key: RailAnchors.self, value: .bounds) { [key: $0] }
    }
}

// MARK: The popouts

/// What a popout holds, by the rail key that opened it.
struct RailPopout: View {
    let which: String
    @ObservedObject var rail: RailState
    @ObservedObject var controller: CanvasController

    var body: some View {
        _ = rail.tick
        let tool = controller.tool
        let s = rail.settings
        return VStack(alignment: .leading, spacing: 0) {
            switch which {
            case "pen":
                InkPopout(types: [.pen, .dotted], tool: tool, onTool: rail.choose, color: rail.ink, onColor: { rail.setInk(false, $0) }, saved: rail.list(\.penSaved),
                          width: rail.penW, presets: [15, 25, 40, 80, 160], maxWidth: 400, onWidth: penWidth, onEyedropper: { rail.eyedrop { rail.setInk(false, $0) } }) { EmptyView() }
            case "line":
                InkPopout(types: [.line, .lineDotted], tool: tool, onTool: rail.choose, color: rail.ink, onColor: { rail.setInk(false, $0) }, saved: rail.list(\.penSaved),
                          width: rail.penW, presets: [15, 25, 40, 80, 160], maxWidth: 400, onWidth: penWidth, onEyedropper: { rail.eyedrop { rail.setInk(false, $0) } }) { angleRow }
            case "highlighter":
                InkPopout(types: [.highlighter, .lineHighlighter], tool: tool, onTool: rail.choose, color: rail.hlInk, onColor: { rail.setInk(true, $0) }, saved: rail.list(\.highSaved),
                          width: rail.hlW, presets: [300, 400, 600, 1000], maxWidth: 1200, onWidth: { w in rail.hlW = w; controller.with { $0.highlighterWidth = w } }, onEyedropper: { rail.eyedrop { rail.setInk(true, $0) } }) {
                    if tool == .lineHighlighter { angleRow }
                    CheckRow(label: "Snap to PDF text", checked: s.snapToPdfText) { snapText(!s.snapToPdfText) }
                }
            case "ink0", "ink1", "ink2":
                let i = Int(which.dropFirst(3)) ?? 0
                VStack(alignment: .leading, spacing: 0) {
                    PopHeading("Colour of this swatch")
                    InkColorPicker(color: s.inkSlots[i], onChange: { slot(i, $0) }, onEyedropper: { rail.eyedrop { slot(i, $0) } })
                    PopHeading("Saved colours")
                    SavedColours(saved: rail.list(\.penSaved), current: s.inkSlots[i]) { slot(i, $0) }
                }
                .frame(width: 312).padding(.vertical, 8)
            case "eraser":
                PopHeading("Eraser")
                HStack(spacing: 2) {
                    ForEach([InkCanvasView.Tool.eraserPart, .eraserStroke], id: \.self) { t in OptionChip(label: toolLabel(t), icon: toolIcon(t), chosen: t == tool) { rail.choose(t) } }
                }
                .padding(.horizontal, 12)
                options(tool)
            case "lasso":
                PopHeading("Selection outline")
                PopRow(text: "Dashed", chosen: !s.solid) { outline(false) }
                PopRow(text: "Solid", chosen: s.solid) { outline(true) }
                options(tool)
                Text("Settings for what you select show in a bar under it.").font(StyType.caption).foregroundStyle(Sty.inkMuted).padding(.horizontal, 16).padding(.vertical, 8)
            case "clip":
                ClipMenu(shelf: rail.shelf ?? ClipShelf(), thumb: { sha in controller.read { $0.pictureThumb(sha) } ?? nil },
                         onSave: { rail.saveClip() },
                         onPlace: { c in rail.choose(.lasso); controller.with { $0.placeClip(c) } }, // the next tap on the page puts it there
                         onRename: { c in rail.naming = c; rail.nameText = c.name },
                         onClose: { rail.open = nil })
            case "more":
                // Only the tools that are not already on the sidebar.
                let onRail = Set(s.sidebar.flatMap { TOOL_GROUPS[$0] ?? [] })
                let rest = InkCanvasView.Tool.allTools.filter { !onRail.contains($0) }
                PopHeading("Other tools")
                if rest.isEmpty { Text("Every tool is on the sidebar.").font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.horizontal, 16).padding(.vertical, 8) }
                ForEach(Array(stride(from: 0, to: rest.count, by: 4)), id: \.self) { start in
                    HStack(spacing: 2) {
                        ForEach(rest[start..<min(start + 4, rest.count)], id: \.self) { t in
                            OptionChip(label: toolLabel(t), icon: toolIcon(t), chosen: t == tool) { rail.choose(t); rail.open = t == .shape ? "shape" : nil }
                        }
                    }
                    .padding(.horizontal, 12)
                }
                if !onRail.contains(tool) { options(tool) } // the options of a tool picked here (connector, bucket, table...)
            case "assist":
                // Hold the pen still at the end of a stroke and a line or shape is drawn clean. These stay open to change several.
                let names = ["off", "low", "medium", "high"]
                PopHeading("Pen assist")
                PopRow(text: "Lines: \(names[s.pLines])") { assist { $0.pLines = ($0.pLines + 1) % 4 } }
                PopRow(text: "Shapes: \(names[s.pShapes])") { assist { $0.pShapes = ($0.pShapes + 1) % 4 } }
                PopRow(text: "Level and upright: \(names[s.pLevel])") { assist { $0.pLevel = ($0.pLevel + 1) % 4 } }
                PopRow(text: "Hold: \(["0.3", "0.5", "0.8", "1.2"][s.pHold]) s") { assist { $0.pHold = ($0.pHold + 1) % 4 } }
            case "ruler":
                PopHeading("Ruler")
                PopRow(text: controller.rulerShown ? "Hide ruler" : "Show ruler") { controller.with { $0.toggleRuler() }; rail.open = nil }
                angleRow
                PopHeading("Units")
                ForEach(RulerUnits.allCases, id: \.self) { u in
                    PopRow(text: ["metric", "inches", "both"][RulerUnits.allCases.firstIndex(of: u) ?? 0], chosen: u == rail.rulerUnits) {
                        rail.rulerUnits = u; controller.with { $0.rulerUnits = u }; rail.open = nil
                    }
                }
            default:
                options(tool) // text, shape, table, connector, bucket
            }
        }
    }

    private var angleRow: some View {
        CheckRow(label: "Show the angle (no snapping)", checked: rail.angleOn) {
            rail.angleOn.toggle()
            let on = rail.angleOn
            controller.with { $0.lineAngle = on }
        }
    }

    private func penWidth(_ w: Int) { rail.penW = w; controller.with { $0.penWidth = w } }

    private func slot(_ i: Int, _ c: UInt32) { rail.settings.inkSlots[i] = c; rail.setInk(false, c); rail.bump() }

    private func outline(_ solid: Bool) { rail.settings.solid = solid; controller.with { $0.solidOutline = solid }; rail.bump() }

    private func snapText(_ on: Bool) { rail.settings.snapToPdfText = on; controller.with { $0.snapToText = on }; rail.bump() }

    private func assist(_ change: (AppSettings) -> Void) {
        change(rail.settings)
        let p = rail.settings.penmanship()
        controller.with { $0.penmanship = p }
        rail.bump()
    }

    /// The options of the tool in use (MainActivity.kt's toolOptions).
    @ViewBuilder private func options(_ tool: InkCanvasView.Tool) -> some View {
        if tool == .eraserStroke || tool == .eraserPart {
            PopHeading("Erase only")
            CheckRow(label: "Everything", checked: rail.erasing.isEmpty) { erase([]) }
            ForEach(EraseOnly.allCases.dropFirst(), id: \.self) { e in
                CheckRow(label: eraseLabel(e), checked: rail.erasing.contains(e)) {
                    var set = rail.erasing
                    if set.contains(e) { set.remove(e) } else { set.insert(e) }
                    erase(set)
                }
            }
        }
        if tool == .shape {
            PopHeading("Shape")
            let all = ShapePreset.allCases
            ForEach(Array(stride(from: 0, to: all.count, by: 4)), id: \.self) { start in
                HStack(spacing: 2) {
                    ForEach(all[start..<min(start + 4, all.count)], id: \.self) { p in
                        ShapeTile(preset: p, chosen: p == rail.preset) { rail.preset = p; controller.with { $0.shapePreset = p }; rail.open = nil }
                    }
                }
                .padding(.horizontal, 8)
            }
        }
        if tool == .table {
            PopRow(text: "Table: \(rail.tRows) rows, \(rail.tCols) columns") { rail.tableDialog = true }
        }
        if tool == .connector {
            PopHeading("Connector")
            PopRow(text: "Route: \(routeLabel(rail.route).lowercased())") {
                let all = Route.allCases, r = all[((all.firstIndex(of: rail.route) ?? 0) + 1) % all.count]
                rail.route = r; controller.with { $0.connectorRoute = r }
            }
            PopRow(text: "Attach: " + (rail.connectAuto ? "aim at the other end" : "exact spot (snaps to side middles)")) {
                rail.connectAuto.toggle(); let a = rail.connectAuto; controller.with { $0.connectAuto = a }
            }
            PopRow(text: "Start: \(headLabel(rail.startHead).lowercased())") {
                let all = Arrowhead.allCases, h = all[((all.firstIndex(of: rail.startHead) ?? 0) + 1) % all.count]
                rail.startHead = h; controller.with { $0.connectorFromHead = h }
            }
            PopRow(text: "End: \(headLabel(rail.endHead).lowercased())") {
                let all = Arrowhead.allCases, h = all[((all.firstIndex(of: rail.endHead) ?? 0) + 1) % all.count]
                rail.endHead = h; controller.with { $0.connectorToHead = h }
            }
        }
        if tool == .bucket {
            PopRow(text: "Fill colour") { rail.picking = 7 }
        }
        if tool == .text {
            PopRow(text: "Text colour") { rail.picking = 1 }
            PopRow(text: "Highlight") { rail.picking = 2 }
            PopRow(text: "Done") { controller.with { $0.finishText() } }
        }
    }

    private func erase(_ set: Set<EraseOnly>) { rail.erasing = set; controller.with { $0.eraseOnly = set } }
}

/// How wide each popout is: small menus only as wide as they need; the big ones have room.
func popoutWidth(_ which: String) -> CGFloat? {
    switch which {
    case "eraser": return 200
    case "text": return 190
    case "shape": return 312
    case "table", "lasso", "connector", "bucket": return 240
    case "ruler": return 220
    default: return nil // 240 to 340 wide, as MainActivity.kt's popWidth
    }
}
