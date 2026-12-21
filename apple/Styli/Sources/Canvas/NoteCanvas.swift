// Untested: written on Linux, not yet built or run. Build it on a Mac (iOS 17 SDK) before trusting any line of it.
import StyliKit
import SwiftUI
import UIKit

/// What the SwiftUI side knows about the canvas, and the way it talks to it: the tool, and whether undo and redo can go.
/// The tool rail reads and sets this; the canvas reports back through its callbacks.
@MainActor
final class CanvasController: ObservableObject {
    @Published var tool: InkCanvasView.Tool = .pen { didSet { if view?.tool != tool { view?.tool = tool } } }
    @Published private(set) var canUndo = false
    @Published private(set) var canRedo = false
    /// How many pages are ticked while pages are chosen for a PDF; nil when they are not being chosen.
    @Published private(set) var chosenCount: Int?
    /// What the lasso has selected, for the selection bar; nil when nothing is (or it is being dragged).
    @Published private(set) var selection: InkCanvasView.SelectionInfo?
    /// Whether the ruler is showing.
    @Published private(set) var rulerShown = false
    /// The pages as they sit on the grid, for the page map under the page; a canvas has one cell.
    @Published private(set) var cells: [MapCell] = []
    /// Which cell is the page in the middle of the screen.
    @Published private(set) var here = 0
    /// How big the page is drawn, in percent of the page fitting the screen.
    @Published var zoom = 100 // set by the canvas view's onZoom
    /// The chart whose data window is open (`isNew`: dragged out with the chart tool, not on the page yet).
    @Published var chartEdit: ChartEditing?
    /// That chart as it is on the page now: it can change while its window is open (its table is typed in, or it is undone).
    @Published fileprivate(set) var chartLive: Chart?
    /// The table whose data window is open.
    @Published var tableEdit: TableEditing?
    fileprivate weak var view: InkCanvasView?
    /// Given the canvas once it is made (the Settings' pens and options go on it).
    var onMake: ((InkCanvasView) -> Void)?
    /// Apple Pencil double-tap: see InkCanvasView.onPencilTap.
    var onPencilTap: (() -> Bool)?

    init(tool: InkCanvasView.Tool = .pen) { self.tool = tool }

    /// What VoiceOver says for the canvas (the page on show and its converted text).
    func describe(_ label: String) {
        view?.isAccessibilityElement = true
        view?.accessibilityLabel = label
    }

    /// Drawing with a finger turned on or off from the note's menu: the open page takes it at once.
    func setFingerDraws(_ on: Bool) { view?.fingerDraws = on }
    func undo() { view?.undo(); refresh() }
    func redo() { view?.redo(); refresh() }

    /// Reads the pages, where each sits and which one is in the middle, off the canvas for the page bar.
    func refreshPages() {
        guard let v = view else { return }
        let pages = v.readingOrder()
        let shown = v.work.page.infinite ? [v.work] : pages
        let c = shown.map { MapCell(col: Int($0.page.col), row: Int($0.page.row), landscape: PageSizes.isLandscape($0.page)) }
        let at = v.centrePage() ?? v.work
        let i = pages.firstIndex { $0 === at } ?? 0
        if cells != c { cells = c }
        if here != i { here = i }
    }

    /// Goes to the page at `i` in reading order.
    func showPage(_ i: Int) {
        guard let v = view else { return }
        let pages = v.readingOrder()
        if pages.indices.contains(i) { v.showPage(pages[i]) }
    }

    func overview() { view?.overview() }
    /// Adds a blank page after the one being written on, and goes to it.
    func insertPageAfter() {
        guard let v = view else { return }
        var made: PageModel?
        v.pagesChanged { made = v.notebook.insertAfter(v.work); return made != nil }
        if let m = made { v.zoomIntoPage(m) }
        refresh()
    }

    /// The working page's look, for the page settings (nil before the canvas is made).
    func pageChoice() -> PageChoice? {
        guard let p = view?.work.page else { return nil }
        return PageChoice(template: p.template, paper: PageSizes.paperOf(p), landscape: PageSizes.isLandscape(p), infinite: p.infinite, color: p.color)
    }

    /// Gives the working page (or every page) the look chosen in the page settings; a page of another size keeps its size.
    func applyPage(_ c: PageChoice, all: Bool) {
        guard let v = view else { return }
        let (w, h) = c.paper.map { PageSizes.of($0, c.landscape) } ?? (Int(v.work.page.width), Int(v.work.page.height))
        var ps = PageSet()
        ps.width = UInt32(truncatingIfNeeded: w); ps.height = UInt32(truncatingIfNeeded: h)
        ps.template = c.template; ps.infinite = c.infinite; ps.color = c.color
        if all { v.setAllPages(ps) } else { v.setPage(ps) }
        refresh()
    }

    /// Puts a picture on the working page (see InkCanvasView.insertPicture). False if it is not a picture or too big.
    func insertPicture(_ data: Data, _ ext: String) -> Bool {
        guard let v = view else { return false }
        let ok = v.insertPicture(data, ext)
        refresh()
        return ok
    }

    /// Adds a PDF's pages (their sizes; the file is already stored as PDF `source`) after the working page, and goes to the first.
    func importPdf(_ sizes: [(Int, Int)], _ source: Int) -> Bool {
        guard let v = view else { return false }
        var made: [PageModel] = []
        // The empty cells follow the new pages' paper, so a landscape PDF in a portrait note is not spaced out like portrait.
        v.pagesChanged { made = v.notebook.appendPdf(v.work, sizes, source); if let f = made.first { v.emptyLook = f.page }; return !made.isEmpty }
        if let f = made.first { v.zoomIntoPage(f) }
        refresh()
        return !made.isEmpty
    }

    /// The PDFs of this note that pages are drawn on, and the pages of one of them shown (see InkCanvasView.pdfSources).
    var pdfSources: Set<Int> { view?.pdfSources() ?? [] }
    func pdfPagesOf(_ source: Int) -> Set<Int> { view?.pdfPagesOf(source) ?? [] }

    /// Makes PDF `source`'s handwriting editable on the pages drawn on it (see InkCanvasView.liftPdfInk).
    func liftPdfInk(_ source: Int, _ clean: Int, _ found: [(size: (Int, Int), strokes: [LiftedStroke])]) -> Int {
        guard let v = view else { return 0 }
        let n = v.liftPdfInk(source, clean, found)
        refresh()
        return n
    }

    /// Whether the system draws the page dark.
    var darkPage: Bool { view?.darkPage ?? false }

    func fitToScreen() { view?.fitToScreen() }

    /// Runs `f` on the canvas, if it is there (the rail's popouts set its colours, widths and options).
    func with(_ f: (InkCanvasView) -> Void) { if let v = view { f(v); refresh() } }

    /// Reads something off the canvas without changing it (safe while SwiftUI draws).
    func read<T>(_ f: (InkCanvasView) -> T) -> T? { view.map(f) }

    /// Whether pages can be chosen in this note (two or more pages, and not a canvas).
    var canChoosePages: Bool { view?.canChoosePages() ?? false }
    func startChoosingPages() { view?.startChoosingPages(); refresh() }
    func stopChoosingPages() { view?.stopChoosingPages(); refresh() }
    /// The ticked pages in reading order; choosing stops.
    func takeChosenPages() -> [PageModel] {
        let pages = view?.chosenPages() ?? []
        stopChoosingPages()
        return pages
    }

    /// Done in the chart window: the chart goes on the page (or replaces itself there).
    func commitChart(_ chart: Chart, _ isNew: Bool) {
        view?.commitChart(chart, isNew)
        chartEdit = nil; chartLive = nil
        refresh()
    }

    func cancelChart() { chartEdit = nil; chartLive = nil }

    /// Done in the table window: its text, header row and alignments go on the table.
    func commitTable(_ id: String, _ grid: [[String]], _ header: Bool, _ align: [Int]) {
        view?.commitTableData(id, grid, header, align)
        tableEdit = nil
        refresh()
    }

    /// "Make chart" in the table window: keeps what was typed, then opens the chart window on a new chart that follows the cells.
    func chartFromTable(_ id: String, _ grid: [[String]], _ header: Bool, _ align: [Int], _ row: Int, _ col: Int, _ rows: Int, _ cols: Int, _ inRows: Bool) {
        view?.commitTableData(id, grid, header, align)
        tableEdit = nil
        if let c = view?.chartFromTable(id, row, col, rows, cols, inRows) { chartEdit = ChartEditing(chart: c, isNew: true); chartLive = nil }
        refresh()
    }

    fileprivate func modelChanged() {
        if let e = chartEdit, !e.isNew { chartLive = view?.chartNow(e.chart.id) }
    }

    fileprivate func refresh() {
        guard let v = view else { return }
        if canUndo != v.canUndo { canUndo = v.canUndo }
        if canRedo != v.canRedo { canRedo = v.canRedo }
        let n = v.choosingPages ? v.chosenPages().count : nil
        if chosenCount != n { chosenCount = n }
        let s = v.selectionInfo()
        if selection != s { selection = s }
        if rulerShown != (v.ruler != nil) { rulerShown = v.ruler != nil }
        if tool != v.tool { tool = v.tool } // the canvas changes tool by itself too (Pencil double-tap, a new text box)
    }
}

/// One page on the map in the page bar: where it sits on the grid, and whether it is wide.
struct MapCell: Equatable {
    let col: Int
    let row: Int
    let landscape: Bool
}

/// A chart whose data window is open.
struct ChartEditing: Identifiable {
    let id = UUID()
    let chart: Chart
    let isNew: Bool
}

/// A table whose data window is open.
struct TableEditing: Identifiable {
    let id = UUID()
    let table: StyliKit.Table
}

/// The handwriting canvas (InkCanvasView) in SwiftUI.
struct NoteCanvas: UIViewRepresentable {
    let notebook: Notebook
    @ObservedObject var controller: CanvasController

    func makeUIView(context: Context) -> InkCanvasView {
        let v = InkCanvasView(notebook: notebook)
        v.tool = controller.tool
        v.darkPage = context.environment.colorScheme == .dark // the page goes dark with the system, as on the tablet
        controller.view = v
        let c = controller
        v.onChanged = { [weak c] in c?.refresh() }
        v.onToolChanged = { [weak c] _ in c?.refresh() }
        v.onChosenChanged = { [weak c] in c?.refresh() }
        v.onDrawn = { [weak c] in c?.refresh() }
        v.onPencilTap = { [weak c] in c?.onPencilTap?() ?? false }
        v.scribbleErase = AppSettingsStore.shared.settings.scribbleErase
        v.fingerDraws = AppSettingsStore.shared.settings.fingerDraws(phone: UIDevice.current.userInterfaceIdiom == .phone)
        // A double-tap on the page does the action chosen in Settings: nothing, the tool before this one, undo, redo,
        // paste, or a tool (a second double-tap goes back to the tool that was in hand).
        v.onDoubleTap = { [weak v, weak c] px, py in
            guard let v = v else { return }
            let s = AppSettingsStore.shared.settings
            let action = PenAction.allCases.indices.contains(s.doubleTap) ? PenAction.allCases[s.doubleTap] : .none
            let before = v.tool
            switch action {
            case .none: return
            case .previous: v.tool = v.previousTool
            case .undo: v.undo()
            case .redo: v.redo()
            case .paste: _ = v.pasteClipboard(at: (px, py))
            default: if let t = action.tool { v.tool = v.tool == InkCanvasView.Tool(t) ? v.previousTool : InkCanvasView.Tool(t) }
            }
            if v.tool != before {
                c?.tool = v.tool
                v.onToolChanged?(v.tool)
            }
            c?.refresh()
        }
        v.onChartEdit = { [weak c] chart, isNew in c?.chartEdit = ChartEditing(chart: chart, isNew: isNew); c?.chartLive = nil }
        v.onTableEdit = { [weak c] t in c?.tableEdit = TableEditing(table: t) }
        v.onModelChanged = { [weak c] in c?.modelChanged() }
        v.onZoom = { [weak c] z in if c?.zoom != z { c?.zoom = z } }
        controller.onMake?(v)
        return v
    }

    func updateUIView(_ v: InkCanvasView, context: Context) {
        if v.tool != controller.tool { v.tool = controller.tool }
        v.darkPage = context.environment.colorScheme == .dark // called again when the system switches light or dark
        v.scribbleErase = AppSettingsStore.shared.settings.scribbleErase
        v.fingerDraws = AppSettingsStore.shared.settings.fingerDraws(phone: UIDevice.current.userInterfaceIdiom == .phone)
    }

    static func dismantleUIView(_ v: InkCanvasView, coordinator: ()) {
        v.finishText() // keep a text box that is still open
    }
}
