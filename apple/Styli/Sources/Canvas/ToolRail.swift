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

/// shortcut: the Swift canvas does not draw with these yet (CanvasInput.swift), so the rail leaves them out until it does.
let UNPORTED_TOOLS: Set<InkCanvasView.Tool> = [.laser, .connector, .bucket]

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
    @Published var picking = 0 // 0 none, 1 text colour, 2 highlight
    @Published var tableDialog = false

    let settings: AppSettings
    let controller: CanvasController

    /// The rail of `file`: its canvas gets the Settings when it is made.
    init(settings: AppSettings, file: NoteFile) {
        self.settings = settings
        controller = CanvasController(tool: NoteView.tool(file.view).map(InkCanvasView.Tool.init) ?? .pen) // the tool this note was left on
        controller.onPencilTap = { [weak self] in self?.pencilTap() ?? false }
        controller.onMake = { [weak self] c in self?.setUp(c, file) }
    }

    func bump() { tick += 1 }

    /// A binding to one of the Settings' colour lists.
    func list(_ key: ReferenceWritableKeyPath<AppSettings, [UInt32]>) -> Binding<[UInt32]> {
        Binding(get: { self.settings[keyPath: key] }, set: { self.settings[keyPath: key] = $0; self.bump() })
    }

    func choose(_ t: InkCanvasView.Tool) {
        controller.tool = t
        if t == .table { tableDialog = true } // ask for the rows and columns first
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
            guard let t = a.tool.map(InkCanvasView.Tool.init), !UNPORTED_TOOLS.contains(t) else { return true }
            choose(t); return true
        }
    }

    /// Gives a canvas the Settings (AppSettings.kt's applyTo): penmanship, outline, the pens a note opens with, where it was left.
    func setUp(_ c: InkCanvasView, _ file: NoteFile) {
        let s = settings
        c.penmanship = s.penmanship()
        c.solidOutline = s.solid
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
        .padding(8)
        return ViewThatFits(in: v ? .vertical : .horizontal) {
            stack
            ScrollView(v ? .vertical : .horizontal, showsIndicators: false) { stack }
        }
        .frame(maxWidth: v ? nil : .infinity, maxHeight: v ? .infinity : nil)
        .background(Sty.surface)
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
            Rectangle().fill(Sty.border).frame(width: side.vertical ? 28 : 1, height: side.vertical ? 1 : 28).padding(6)
        } else if key == "gap" {
            Color.clear.frame(width: side.vertical ? 1 : 28, height: side.vertical ? 28 : 1)
        } else if let d = SidebarItems.def(key) {
            if let group = TOOL_GROUPS[key] {
                if !group.allSatisfy(UNPORTED_TOOLS.contains) {
                    button(key, d.label, d.icon, chosen: group.contains(tool)) { rail.toolButton(key) }
                }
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
                default:
                    // shortcut: "image", "clip" and "ruler" need the photo picker, the clip shelf and the ruler, which the Swift canvas has not got yet.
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
                          width: rail.penW, presets: [15, 25, 40, 80, 160], maxWidth: 400, onWidth: penWidth) { EmptyView() }
            case "line":
                InkPopout(types: [.line, .lineDotted], tool: tool, onTool: rail.choose, color: rail.ink, onColor: { rail.setInk(false, $0) }, saved: rail.list(\.penSaved),
                          width: rail.penW, presets: [15, 25, 40, 80, 160], maxWidth: 400, onWidth: penWidth) { angleRow }
            case "highlighter":
                // shortcut: "Snap to PDF text" is left out: the Swift canvas has no PDF text yet.
                InkPopout(types: [.highlighter, .lineHighlighter], tool: tool, onTool: rail.choose, color: rail.hlInk, onColor: { rail.setInk(true, $0) }, saved: rail.list(\.highSaved),
                          width: rail.hlW, presets: [300, 400, 600, 1000], maxWidth: 1200, onWidth: { w in rail.hlW = w; controller.with { $0.highlighterWidth = w } }) {
                    if tool == .lineHighlighter { angleRow }
                }
            case "ink0", "ink1", "ink2":
                let i = Int(which.dropFirst(3)) ?? 0
                VStack(alignment: .leading, spacing: 0) {
                    PopHeading("Colour of this swatch")
                    InkColorPicker(color: s.inkSlots[i]) { slot(i, $0) }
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
                Text("Settings for what you select show in a bar under it.").font(.system(size: 12)).foregroundStyle(Sty.inkMuted).padding(.horizontal, 16).padding(.vertical, 8)
            case "more":
                // Only the tools that are not already on the sidebar.
                let onRail = Set(s.sidebar.flatMap { TOOL_GROUPS[$0] ?? [] })
                let rest = InkCanvasView.Tool.allTools.filter { !onRail.contains($0) && !UNPORTED_TOOLS.contains($0) }
                PopHeading("Other tools")
                if rest.isEmpty { Text("Every tool is on the sidebar.").font(.system(size: 13)).foregroundStyle(Sty.inkMuted).padding(.horizontal, 16).padding(.vertical, 8) }
                ForEach(Array(stride(from: 0, to: rest.count, by: 4)), id: \.self) { start in
                    HStack(spacing: 2) {
                        ForEach(rest[start..<min(start + 4, rest.count)], id: \.self) { t in
                            OptionChip(label: toolLabel(t), icon: toolIcon(t), chosen: t == tool) { rail.choose(t); rail.open = t == .shape ? "shape" : nil }
                        }
                    }
                    .padding(.horizontal, 12)
                }
            case "assist":
                // Hold the pen still at the end of a stroke and a line or shape is drawn clean. These stay open to change several.
                let names = ["off", "low", "medium", "high"]
                PopHeading("Pen assist")
                PopRow(text: "Lines: \(names[s.pLines])") { assist { $0.pLines = ($0.pLines + 1) % 4 } }
                PopRow(text: "Shapes: \(names[s.pShapes])") { assist { $0.pShapes = ($0.pShapes + 1) % 4 } }
                PopRow(text: "Level and upright: \(names[s.pLevel])") { assist { $0.pLevel = ($0.pLevel + 1) % 4 } }
                PopRow(text: "Hold: \(["0.3", "0.5", "0.8", "1.2"][s.pHold]) s") { assist { $0.pHold = ($0.pHold + 1) % 4 } }
            default:
                options(tool) // text, shape, table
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
    case "table", "lasso": return 240
    case "pen", "line", "highlighter", "ink0", "ink1", "ink2": return nil // as wide as they are (312)
    default: return 260
    }
}
