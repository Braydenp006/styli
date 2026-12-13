// Untested: written on Linux; not compiled until it is built on a Mac.
// Ported from TableDialog.kt. The draft (what is typed) is StyliKit's TableDraft, tested there.
import StyliKit
import SwiftUI
import UIKit

/// The window where a table's typed text is entered: the whole table as a grid of fields, a header row tick, an alignment
/// for each column (left, middle, right), paste from and copy to a spreadsheet, and "Make chart", which draws a chart that
/// follows a block of the cells. `onDone` gets the grid, the header tick and the alignments.
struct TableDialog: View {
    let onDone: (_ grid: [[String]], _ header: Bool, _ align: [Int]) -> Void
    let onChart: (_ grid: [[String]], _ header: Bool, _ align: [Int], _ row: Int, _ col: Int, _ rows: Int, _ cols: Int, _ seriesInRows: Bool) -> Void
    let onCancel: () -> Void
    @State private var d: TableDraft

    private let cellW: CGFloat = 130
    private static let ALIGNS = ["left", "middle", "right"]

    init(
        table: StyliKit.Table,
        onDone: @escaping ([[String]], Bool, [Int]) -> Void,
        onChart: @escaping ([[String]], Bool, [Int], Int, Int, Int, Int, Bool) -> Void,
        onCancel: @escaping () -> Void
    ) {
        self.onDone = onDone
        self.onChart = onChart
        self.onCancel = onCancel
        _d = State(initialValue: TableDraft(table))
    }

    var body: some View {
        VStack(spacing: 0) {
            DataWindowHeader(title: "Table data", onCancel: onCancel) { onDone(d.cells, d.header, d.align) }
            ScrollView {
                VStack(alignment: .leading, spacing: StySize.space3) {
                    FlowLayout(spacing: 6, lineSpacing: 6) {
                        DataChip(label: "Header row", on: d.header, tick: true) { d.header.toggle() }
                        Button("Paste from clipboard") { d.paste(TableChart.parseDelimited(UIPasteboard.general.string ?? "")) }
                            .buttonStyle(StyButtonStyle())
                        Button("Copy as text") { UIPasteboard.general.string = d.text }.buttonStyle(StyButtonStyle())
                    }
                    ScrollView(.horizontal) {
                        VStack(alignment: .leading, spacing: 4) {
                            HStack(spacing: 6) { // each column's alignment: tap to change
                                ForEach(Array(0..<d.cols), id: \.self) { c in
                                    let a = d.align.indices.contains(c) ? d.align[c] : 0
                                    DataChip(label: "Column \(c + 1): " + Self.ALIGNS[a], on: false) {
                                        if d.align.indices.contains(c) { d.align[c] = (a + 1) % 3 }
                                    }
                                    .frame(width: cellW, alignment: .leading)
                                }
                            }
                            ForEach(Array(0..<d.rows), id: \.self) { r in
                                HStack(spacing: 6) {
                                    ForEach(Array(0..<d.cols), id: \.self) { c in DataField(label: nil, text: cell(r, c), width: cellW) }
                                }
                            }
                        }
                        .padding(.vertical, StySize.space2)
                    }
                    FlowLayout(spacing: 6, lineSpacing: 6) {
                        Button("Add row") { d.addRow() }.buttonStyle(StyButtonStyle()).disabled(d.rows >= StyliKit.Table.MAX_LINES)
                        Button("Add column") { d.addCol() }.buttonStyle(StyButtonStyle()).disabled(d.cols >= StyliKit.Table.MAX_LINES)
                    }
                    Text("Chart from cells").font(StyType.heading).foregroundStyle(Sty.ink).padding(.top, StySize.space2)
                    Text("Draws a chart that follows these cells: the first row and column are the names, the rest the numbers.")
                        .font(StyType.small).foregroundStyle(Sty.inkMuted)
                    HStack(spacing: StySize.space2) {
                        DataField(label: "First row", text: $d.fromRow, width: 100, number: true)
                        DataField(label: "Last row", text: $d.toRow, width: 100, number: true)
                        DataField(label: "First column", text: $d.fromCol, width: 100, number: true)
                        DataField(label: "Last column", text: $d.toCol, width: 100, number: true)
                    }
                    DataChip(label: "Each row is a series (otherwise each column)", on: d.inRows, tick: true) { d.inRows.toggle() }
                    Button("Make chart") {
                        if let b = d.block() { onChart(d.cells, d.header, d.align, b.row, b.col, b.rows, b.cols, d.inRows) }
                    }
                    .buttonStyle(StyButtonStyle())
                    .disabled(d.block() == nil)
                }
                .padding(StySize.space4)
            }
        }
        .background(Sty.surface.ignoresSafeArea())
    }

    /// A cell's text, safe while rows and columns come and go.
    private func cell(_ r: Int, _ c: Int) -> Binding<String> {
        Binding(
            get: { d.cells.indices.contains(r) && d.cells[r].indices.contains(c) ? d.cells[r][c] : "" },
            set: { v in if d.cells.indices.contains(r) && d.cells[r].indices.contains(c) { d.cells[r][c] = v } }
        )
    }
}
