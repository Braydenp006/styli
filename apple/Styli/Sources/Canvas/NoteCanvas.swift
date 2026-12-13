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

    func undo() { view?.undo(); refresh() }
    func redo() { view?.redo(); refresh() }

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
        controller.view = v
        let c = controller
        v.onChanged = { [weak c] in c?.refresh() }
        v.onToolChanged = { [weak c] _ in c?.refresh() }
        v.onChosenChanged = { [weak c] in c?.refresh() }
        v.onDrawn = { [weak c] in c?.refresh() }
        v.onPencilTap = { [weak c] in c?.onPencilTap?() ?? false }
        v.onChartEdit = { [weak c] chart, isNew in c?.chartEdit = ChartEditing(chart: chart, isNew: isNew); c?.chartLive = nil }
        v.onTableEdit = { [weak c] t in c?.tableEdit = TableEditing(table: t) }
        v.onModelChanged = { [weak c] in c?.modelChanged() }
        controller.onMake?(v)
        return v
    }

    func updateUIView(_ v: InkCanvasView, context: Context) {
        if v.tool != controller.tool { v.tool = controller.tool }
    }

    static func dismantleUIView(_ v: InkCanvasView, coordinator: ()) {
        v.finishText() // keep a text box that is still open
    }
}
