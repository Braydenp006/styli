import Foundation

// From OverviewTaps.kt.

/// What a finger tap does in the overview (the pages seen from afar). No UIKit types, so it can be unit tested.
///
/// Adding a page takes two taps, so a stray tap adds nothing: the first tap on an empty cell shows a plus in it, and a
/// tap on that plus adds the page. While pages are being chosen for a PDF, a tap on a page ticks or unticks it.
public enum OverviewTaps {
    public enum EmptyTap: Equatable { case showPlus, addPage }

    /// A tap at ([x], [y]) on the empty cell [cell], whose box on the screen is [x0], [y0] to [x1], [y1]. [armed] is the
    /// cell already showing a plus, if any. Only a tap on that plus adds a page; any other tap on an empty cell shows the
    /// plus there (and takes it away from the cell that had it).
    public static func emptyCell(_ armed: (Int, Int)?, _ cell: (Int, Int), _ x0: Double, _ y0: Double, _ x1: Double, _ y1: Double,
                                 _ x: Double, _ y: Double, minRadius: Double) -> EmptyTap {
        if let a = armed, a == cell, onPlus(x0, y0, x1, y1, x, y, minRadius: minRadius) { return .addPage }
        return .showPlus
    }

    /// The radius of the round plus button in a cell's box: a third of its shorter side, but never smaller than [minRadius] (about a fingertip).
    public static func plusRadius(_ x0: Double, _ y0: Double, _ x1: Double, _ y1: Double, minRadius: Double) -> Double {
        max(min(x1 - x0, y1 - y0) / 3, minRadius)
    }

    /// Whether ([x], [y]) is on the plus button in the middle of the box [x0], [y0] to [x1], [y1].
    public static func onPlus(_ x0: Double, _ y0: Double, _ x1: Double, _ y1: Double, _ x: Double, _ y: Double, minRadius: Double) -> Bool {
        hypot(x - (x0 + x1) / 2, y - (y0 + y1) / 2) <= plusRadius(x0, y0, x1, y1, minRadius: minRadius)
    }

    /// [chosen] with [page] ticked if it was not, or unticked if it was.
    public static func toggle<T: Hashable>(_ chosen: Set<T>, _ page: T) -> Set<T> {
        chosen.contains(page) ? chosen.subtracting([page]) : chosen.union([page])
    }

    /// The chosen pages in the order they are exported (the note's reading order, [order]), whatever order they were tapped in.
    public static func inOrder(_ order: [PageModel], _ chosen: [PageModel]) -> [PageModel] {
        let ids = Set(chosen.map { ObjectIdentifier($0) })
        return order.filter { ids.contains(ObjectIdentifier($0)) }
    }
}
