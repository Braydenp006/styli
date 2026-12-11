// Ported from ChartMaps.kt.

import Foundation

/// The outlines a map chart draws: the world's countries, Canada's provinces and territories and the US states. They
/// are the core's own files (core/internal/inkdraw/maps, made by tools/maps/build.py, already projected), read here the
/// same way, so the tablet and the core draw the same picture and match the same names. No Android, so it is tested on
/// the JVM.
public enum ChartMaps {
    /// The maps there are, as a chart names them ([Chart.map]); an unknown or empty name is the world.
    public static let NAMES = ["world", "canada", "usa"]

    /// How a map is named in the chart window.
    public static func label(_ name: String) -> String {
        switch name { case "canada": return "Canada"; case "usa": return "United States"; default: return "World" }
    }

    /// The folder the `<name>.map` files are read from. Kotlin reads them as class-path resources; the app copies them
    /// into its bundle (see apple/Styli/project.yml), and the tests point this at the core's folder.
    public static var folder: URL? = Bundle.main.resourceURL

    /// A region: its code and name, where its label goes, and its outline as rings of x, y pairs in map units (y down).
    public struct Region {
        public let code: String
        public let name: String
        public let keys: [String]
        public let lx: Double
        public let ly: Double
        public let rings: [[Double]]
    }

    /// A class, as the map read once is shared (Kotlin's tests compare it by identity).
    public final class GeoMap {
        public let w: Double
        public let h: Double
        public let regions: [Region]
        private let byKey: [String: Int]

        public init(_ w: Double, _ h: Double, _ regions: [Region], _ byKey: [String: Int]) {
            self.w = w; self.h = h; self.regions = regions; self.byKey = byKey
        }

        /// The region a category names (by code or name, ignoring case, accents, spaces and dots), or -1.
        public func find(_ s: String) -> Int { byKey[key(s)] ?? -1 }
    }

    nonisolated(unsafe) private static var loaded: [String: GeoMap] = [:]
    private static let lock = NSLock() // Kotlin's @Synchronized

    /// The map called [name], read once; the world for a name there is none of.
    public static func named(_ name: String) -> GeoMap {
        lock.lock(); defer { lock.unlock() }
        let n = NAMES.contains(name) ? name : "world"
        if let m = loaded[n] { return m }
        let text = folder.flatMap { try? String(contentsOf: $0.appendingPathComponent("\(n).map"), encoding: .utf8) }
        let m = text.flatMap { parse($0) } ?? GeoMap(1.0, 1.0, [], [:])
        loaded[n] = m
        return m
    }

    /// Reads the format tools/maps/build.py writes; null if the first line is not a map's.
    public static func parse(_ s: String) -> GeoMap? {
        // components(separatedBy:) splits on "\n" alone, as Kotlin does (a Swift Character would keep "\r\n" whole)
        let lines = s.components(separatedBy: "\n")
        let head = lines[0].trimmingCharacters(in: .whitespacesAndNewlines).split(whereSeparator: { $0.isWhitespace }).map(String.init)
        if head.count < 5 || head[0] != "styli-map" || head[1] != "1" { return nil }
        let w = max(1.0, Double(head[3]) ?? 0.0); let h = max(1.0, Double(head[4]) ?? 0.0)
        struct Building { let code: String; let name: String; let keys: [String]; let lx: Double; let ly: Double; var rings: [[Double]] = [] }
        var regions: [Building] = []
        for ln in lines.dropFirst() {
            let f = ln.components(separatedBy: "\t")
            if f[0] == "R" && f.count >= 6 {
                let keys = ([f[1], f[2]] + f[3].components(separatedBy: "|")).map { key($0) }.filter { !$0.isEmpty }
                regions.append(Building(code: f[1], name: f[2], keys: keys, lx: Double(f[4]) ?? 0.0, ly: Double(f[5]) ?? 0.0))
            } else if f[0] == "P" && f.count >= 2 && !regions.isEmpty {
                let nums = f[1].trimmingCharacters(in: .whitespacesAndNewlines).split(whereSeparator: { $0.isWhitespace }).map(String.init)
                var ring = [Double](repeating: 0.0, count: nums.count / 2 * 2)
                var x = 0.0; var y = 0.0
                var i = 0
                // Kotlin's toDouble() throws on a bad number; the files are the core's own, so a bad one counts as 0 here
                while i + 1 < nums.count { x += Double(nums[i]) ?? 0.0; y += Double(nums[i + 1]) ?? 0.0; ring[i] = x; ring[i + 1] = y; i += 2 }
                regions[regions.count - 1].rings.append(ring)
            }
        }
        // Codes and names win over the other names when two regions share one (as in the core).
        var byKey: [String: Int] = [:]
        for pass in 0...1 { for (i, r) in regions.enumerated() { for (j, k) in r.keys.enumerated() where (pass == 0) == (j < 2) { if byKey[k] == nil { byKey[k] = i } } } }
        return GeoMap(w, h, regions.map { Region(code: $0.code, name: $0.name, keys: $0.keys, lx: $0.lx, ly: $0.ly, rings: $0.rings) }, byKey)
    }

    /// The plain letter for an accented Latin one: the same table as the core's maps.go, so both match the same names.
    private static let FOLD: [Unicode.Scalar: Unicode.Scalar] = {
        var m: [Unicode.Scalar: Unicode.Scalar] = [:]
        for (plain, accented) in [("a", "àáâãäåā"), ("c", "çčć"), ("e", "èéêëē"), ("i", "ìíîï"), ("n", "ñ"), ("o", "òóôõöøō"), ("s", "šś"), ("u", "ùúûüū"), ("y", "ýÿ"), ("z", "žźż")] as [(Unicode.Scalar, String)] {
            for ch in accented.unicodeScalars { m[ch] = plain }
        }
        return m
    }()

    /// A name as it is matched: lower case, accents dropped, "&" read as "and", and only letters and digits kept.
    public static func key(_ s: String) -> String {
        var b = String.UnicodeScalarView()
        // scalar by scalar, as Kotlin goes char by char (an accent written as its own mark is dropped, not folded)
        for c0 in s.replacingOccurrences(of: "&", with: "and").lowercased().unicodeScalars {
            let c = FOLD[c0] ?? c0
            if ("a"..."z").contains(c) || ("0"..."9").contains(c) { b.append(c) }
        }
        return String(b)
    }

    /// The value of each region a map chart names (two rows naming one region add up), the lowest and highest, and the rows that name no region.
    public struct Data {
        public let map: GeoMap
        public let value: [Int: Double]
        public let lo: Double
        public let hi: Double
        public let unknown: [Int]

        /// How far up the colour ramp [v] sits (0 the lowest, 1 the highest; 1 when all are the same).
        public func shadeOf(_ v: Double) -> Double { hi <= lo ? 1.0 : (v - lo) / (hi - lo) }
    }

    public static func data(_ c: Chart) -> Data {
        let m = named(c.map)
        var value: [Int: Double] = [:]
        var unknown: [Int] = []
        if let s = c.series.first {
            for (i, name) in c.categories.enumerated() {
                guard let v = s.at(i) else { continue }
                let r = m.find(name)
                if r < 0 { unknown.append(i) } else { value[r] = (value[r] ?? 0.0) + v }
            }
        }
        return Data(map: m, value: value, lo: value.values.min() ?? 0.0, hi: value.values.max() ?? 0.0, unknown: unknown)
    }

    /// The categories of [c] that name no region on its map (the chart window marks them).
    public static func unknownNames(_ c: Chart) -> Set<Int> {
        let m = named(c.map)
        return Set(c.categories.indices.filter { !c.categories[$0].allSatisfy(\.isWhitespace) && m.find(c.categories[$0]) < 0 })
    }

    /// The scale and offset that put the map's units in the middle of [p], as large as fits, not stretched.
    public static func fit(_ m: GeoMap, _ p: Box) -> (Double, Double, Double) {
        let s = min((p.r - p.l) / m.w, (p.b - p.t) / m.h)
        return (s, p.l + ((p.r - p.l) - m.w * s) / 2, p.t + ((p.b - p.t) - m.h * s) / 2)
    }
}
