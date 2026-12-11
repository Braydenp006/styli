// Untested: written on Linux from ToolRail.kt (SvgIcon, which parses with Android's PathParser); not compiled until it is built on a Mac.
import Foundation

/// The 24-grid icon paths (Icons24, Lucide style) read into absolute moves, lines, curves and closes, so SwiftUI can stroke
/// them. Plain Swift with no drawing, so the reading can be checked anywhere. Arcs become cubic curves.
enum SvgPath {
    enum Op: Equatable {
        case move(Double, Double)
        case line(Double, Double)
        case cubic(Double, Double, Double, Double, Double, Double)
        case quad(Double, Double, Double, Double)
        case close
    }

    /// Reads `d`. Anything it does not understand ends the path there (the icons are ours, so that is a typo to fix).
    static func parse(_ d: String) -> [Op] {
        var s = Scanner(Array(d.utf8))
        var ops: [Op] = []
        var cmd: UInt8 = 0
        var x = 0.0, y = 0.0, sx = 0.0, sy = 0.0 // the pen, and where the subpath started
        var lastCtrl: (Double, Double)? // the last cubic's second control point, for S
        var lastQuad: (Double, Double)? // the last quad's control point, for T
        while true {
            s.skipSeparators()
            guard let c = s.peek() else { break }
            if (c >= 65 && c <= 90) || (c >= 97 && c <= 122) { cmd = c; s.i += 1 } else if cmd == 0 { break }
            let rel = cmd >= 97
            let up = rel ? cmd - 32 : cmd
            func num() -> Double? { s.number() }
            func pt() -> (Double, Double)? {
                guard let a = num(), let b = num() else { return nil }
                return rel ? (x + a, y + b) : (a, b)
            }
            var ctrl: (Double, Double)? = nil, quadCtrl: (Double, Double)? = nil
            switch up {
            case 77: // M
                guard let p = pt() else { return ops }
                ops.append(.move(p.0, p.1)); (x, y) = p; (sx, sy) = p
                cmd = rel ? 108 : 76 // more pairs after a move are lines
            case 76: // L
                guard let p = pt() else { return ops }
                ops.append(.line(p.0, p.1)); (x, y) = p
            case 72: // H
                guard let a = num() else { return ops }
                x = rel ? x + a : a; ops.append(.line(x, y))
            case 86: // V
                guard let a = num() else { return ops }
                y = rel ? y + a : a; ops.append(.line(x, y))
            case 67: // C
                guard let c1 = pt(), let c2 = pt(), let p = pt() else { return ops }
                ops.append(.cubic(c1.0, c1.1, c2.0, c2.1, p.0, p.1)); (x, y) = p; ctrl = c2
            case 83: // S
                let c1 = lastCtrl.map { (2 * x - $0.0, 2 * y - $0.1) } ?? (x, y)
                guard let c2 = pt(), let p = pt() else { return ops }
                ops.append(.cubic(c1.0, c1.1, c2.0, c2.1, p.0, p.1)); (x, y) = p; ctrl = c2
            case 81: // Q
                guard let c1 = pt(), let p = pt() else { return ops }
                ops.append(.quad(c1.0, c1.1, p.0, p.1)); (x, y) = p; quadCtrl = c1
            case 84: // T
                let c1 = lastQuad.map { (2 * x - $0.0, 2 * y - $0.1) } ?? (x, y)
                guard let p = pt() else { return ops }
                ops.append(.quad(c1.0, c1.1, p.0, p.1)); (x, y) = p; quadCtrl = c1
            case 65: // A: rx ry rotation large-arc sweep x y (the two flags may be written with no space: "013 3")
                guard let rx = num(), let ry = num(), let rot = num(), let large = s.flag(), let sweep = s.flag(), let p = pt() else { return ops }
                ops.append(contentsOf: arc(x, y, rx, ry, rot, large, sweep, p.0, p.1)); (x, y) = p
            case 90: // Z
                ops.append(.close); (x, y) = (sx, sy)
                cmd = 0
            default:
                return ops
            }
            lastCtrl = ctrl; lastQuad = quadCtrl
        }
        return ops
    }

    /// An SVG arc from (x0, y0) to (x, y) as cubic curves (the SVG spec's endpoint-to-centre conversion, F.6.5).
    static func arc(_ x0: Double, _ y0: Double, _ rx0: Double, _ ry0: Double, _ rotDeg: Double, _ large: Bool, _ sweep: Bool, _ x: Double, _ y: Double) -> [Op] {
        if x0 == x && y0 == y { return [] }
        var rx = abs(rx0), ry = abs(ry0)
        if rx == 0 || ry == 0 { return [.line(x, y)] }
        let phi = rotDeg * .pi / 180, cp = cos(phi), sp = sin(phi)
        let dx = (x0 - x) / 2, dy = (y0 - y) / 2
        let x1 = cp * dx + sp * dy, y1 = -sp * dx + cp * dy
        let l = (x1 * x1) / (rx * rx) + (y1 * y1) / (ry * ry)
        if l > 1 { rx *= l.squareRoot(); ry *= l.squareRoot() }
        let num = rx * rx * ry * ry - rx * rx * y1 * y1 - ry * ry * x1 * x1
        let den = rx * rx * y1 * y1 + ry * ry * x1 * x1
        var k = (max(0, num) / den).squareRoot()
        if large == sweep { k = -k }
        let cx1 = k * rx * y1 / ry, cy1 = -k * ry * x1 / rx
        let cx = cp * cx1 - sp * cy1 + (x0 + x) / 2, cy = sp * cx1 + cp * cy1 + (y0 + y) / 2
        func angle(_ ux: Double, _ uy: Double, _ vx: Double, _ vy: Double) -> Double { atan2(ux * vy - uy * vx, ux * vx + uy * vy) }
        let t1 = angle(1, 0, (x1 - cx1) / rx, (y1 - cy1) / ry)
        var dt = angle((x1 - cx1) / rx, (y1 - cy1) / ry, (-x1 - cx1) / rx, (-y1 - cy1) / ry)
        if !sweep && dt > 0 { dt -= 2 * .pi } else if sweep && dt < 0 { dt += 2 * .pi }
        let n = Int((abs(dt) / (.pi / 2)).rounded(.up))
        let step = dt / Double(n)
        let a = 4.0 / 3.0 * tan(step / 4)
        func at(_ t: Double) -> (Double, Double, Double, Double) { // the point at t, and its derivative
            let ex = rx * cos(t), ey = ry * sin(t), dex = -rx * sin(t), dey = ry * cos(t)
            return (cx + cp * ex - sp * ey, cy + sp * ex + cp * ey, cp * dex - sp * dey, sp * dex + cp * dey)
        }
        var out: [Op] = []
        var t = t1
        for i in 0..<n {
            let p = at(t), q = at(t + step)
            let end = i == n - 1 ? (x, y) : (q.0, q.1)
            out.append(.cubic(p.0 + a * p.2, p.1 + a * p.3, q.0 - a * q.2, q.1 - a * q.3, end.0, end.1))
            t += step
        }
        return out
    }

    /// Reads numbers out of the path's bytes as SVG writes them ("-.7", "1.5e-2", "2-4" is two numbers, ".5.5" too).
    private struct Scanner {
        let b: [UInt8]
        var i = 0
        init(_ b: [UInt8]) { self.b = b }

        func peek() -> UInt8? { i < b.count ? b[i] : nil }

        mutating func skipSeparators() { while let c = peek(), c == 32 || c == 44 || c == 9 || c == 10 || c == 13 { i += 1 } }

        mutating func flag() -> Bool? {
            skipSeparators()
            guard let c = peek(), c == 48 || c == 49 else { return nil }
            i += 1
            return c == 49
        }

        mutating func number() -> Double? {
            skipSeparators()
            let start = i
            if let c = peek(), c == 43 || c == 45 { i += 1 }
            var digits = false, dot = false
            while let c = peek() {
                if c >= 48 && c <= 57 { digits = true; i += 1 } else if c == 46 && !dot { dot = true; i += 1 } else { break }
            }
            if digits, let c = peek(), c == 101 || c == 69 { // an exponent
                let mark = i
                i += 1
                if let s = peek(), s == 43 || s == 45 { i += 1 }
                var exp = false
                while let c = peek(), c >= 48 && c <= 57 { exp = true; i += 1 }
                if !exp { i = mark }
            }
            guard digits else { i = start; return nil }
            return Double(String(decoding: b[start..<i], as: UTF8.self))
        }
    }
}
