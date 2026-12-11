import Foundation

/// How far the sheet under a notebook's page is open: folded to its bar, half (the converted text under the page), or tall (most of the screen).
public enum SheetHeight: CaseIterable { case closed, half, tall }

/// The sheet's heights and where a drag lands, as plain functions so they can be tested without a device.
public enum SheetState {
    public static let CLOSED_DP: Float = 56
    public static let HALF_DP: Float = 216
    public static let TALL_SHARE: Float = 0.8 // of the screen's height
    public static let FLING_DP: Float = 600 // dp per second: a quicker flick goes on to the next height in its direction

    public static func dp(_ h: SheetHeight, _ screenDp: Float) -> Float {
        switch h {
        case .closed: return CLOSED_DP
        case .half: return HALF_DP
        case .tall: return max(HALF_DP, screenDp * TALL_SHARE)
        }
    }

    /// The arrow button only opens (to half) and folds; taller is a drag of the bar.
    public static func next(_ h: SheetHeight) -> SheetHeight { h == .closed ? .half : .closed }

    /// Where a drag of the bar ends: a flick ([upDps] dp per second, upwards positive) goes on to the next height that way from where it was
    /// let go ([atDp]), a slow drag to the nearest height.
    public static func settle(_ atDp: Float, _ upDps: Float, _ screenDp: Float) -> SheetHeight {
        let all = SheetHeight.allCases
        if upDps > FLING_DP { return all.first { dp($0, screenDp) > atDp } ?? .tall }
        if upDps < -FLING_DP { return all.last { dp($0, screenDp) < atDp } ?? .closed }
        return all.min { abs(dp($0, screenDp) - atDp) < abs(dp($1, screenDp) - atDp) }! // the first of equals, as minBy
    }
}
