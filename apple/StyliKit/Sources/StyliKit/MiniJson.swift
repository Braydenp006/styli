import Foundation

/// A JSON object as MiniJson reads and writes it: keys keep the order they came in, as Kotlin's LinkedHashMap does
/// (Swift's Dictionary does not, and the order shows in what is written back). Values are `nil`, `Bool`, `Int`
/// (whole numbers, Kotlin's Long), `Decimal` (other numbers, Kotlin's BigDecimal), `String`, `[Any?]` and `JsonMap`. A number
/// too large or too small for Decimal (its exponent stops at ±128; BigDecimal's does not) is a `JsonNumber`, kept as its text.
public struct JsonMap: Sequence, ExpressibleByDictionaryLiteral {
    public private(set) var keys: [String] = []
    private var values: [String: Any?] = [:]

    public init() {}

    /// Later pairs with the same key replace the value and keep the first place, as `put` on a LinkedHashMap does.
    public init(_ pairs: [(String, Any?)]) { for (k, v) in pairs { put(k, v) } }

    public init(dictionaryLiteral elements: (String, Any?)...) { self.init(elements) }

    public var count: Int { keys.count }
    public var isEmpty: Bool { keys.isEmpty }

    /// The value at [key]: nil when it is missing or is JSON null (Kotlin's `map[key]`).
    public subscript(key: String) -> Any? {
        if let v = values[key] { return v }
        return nil
    }

    public func contains(_ key: String) -> Bool { values[key] != nil }

    public mutating func put(_ key: String, _ value: Any?) {
        if values[key] == nil { keys.append(key) }
        values[key] = .some(value)
    }

    public func makeIterator() -> AnyIterator<(key: String, value: Any?)> {
        var i = 0
        return AnyIterator {
            guard i < keys.count else { return nil }
            let k = keys[i]; i += 1
            return (k, self[k])
        }
    }
}

/// A number BigDecimal can hold and Decimal cannot (such as 1.5e+300), kept exactly as it was written, and written back so.
public struct JsonNumber: Equatable, CustomStringConvertible {
    public let text: String
    public init(text: String) { self.text = text }
    public var description: String { text }
}

/// Just enough JSON for the small files beside the notes (`file.json`, `.folder.json`, `trash.json`): one object of
/// strings, numbers (whole ones are Long), true or false, null, lists, and objects of those (the Markdown files' details in
/// `.folder.json`). A `note.json` may hold fields of a later version, so all of JSON is read and can be written back. Written as readable, indented text. There is
/// no JSON library on the JVM test classpath, and these files are too small to need one.
public enum MiniJson {
    /// What `parse` throws (Kotlin's IllegalArgumentException).
    public struct BadJson: Error, CustomStringConvertible {
        public let message: String
        public var description: String { message }
    }

    public static func write(_ map: JsonMap) -> String {
        "{\n" + map.map { "  \(quote($0.key)): \(value($0.value))" }.joined(separator: ",\n") + "\n}\n"
    }

    private static func value(_ v: Any?) -> String {
        guard let v else { return "null" }
        switch v {
        case let b as Bool: return b ? "true" : "false"
        case let n as Int: return String(n)
        case let n as JsonNumber: return n.text
        case let d as Decimal: return d.description // shortcut: Decimal prints "1.0" as "1" and "1E+5" as "100000" (same value), where BigDecimal keeps its text
        case let s as String: return quote(s)
        case let l as [Any?]: return "[" + l.map { value($0) }.joined(separator: ", ") + "]"
        case let m as JsonMap: return "{\n    " + m.map { "\(quote($0.key)): \(value($0.value))" }.joined(separator: ",\n    ") + "\n  }"
        default: preconditionFailure("cannot write \(type(of: v))")
        }
    }

    private static func quote(_ s: String) -> String {
        var out = "\""
        for c in s.unicodeScalars {
            switch c {
            case "\"": out += "\\\""
            case "\\": out += "\\\\"
            case "\n": out += "\\n"
            case "\t": out += "\\t"
            case "\r": out += "\\r"
            default:
                if c.value < 0x20 {
                    let h = String(c.value, radix: 16)
                    out += "\\u" + String(repeating: "0", count: 4 - h.count) + h
                } else {
                    out.unicodeScalars.append(c)
                }
            }
        }
        return out + "\""
    }

    /// The object in [text]; throws `BadJson` if it is not one this writer could have made.
    public static func parse(_ text: String) throws -> JsonMap {
        var p = Parser(Array(text.utf16)) // Kotlin counts UTF-16 units, and a \u escape is one of them
        return try p.obj()
    }

    private struct Parser {
        let t: [UInt16]
        var i = 0
        init(_ t: [UInt16]) { self.t = t }

        func fail() -> BadJson { BadJson(message: "bad JSON near position \(i)") }
        func at(_ c: Character) -> Bool { i < t.count && t[i] == c.utf16.first! }
        func startsWith(_ s: String) -> Bool {
            let u = Array(s.utf16)
            return i + u.count <= t.count && Array(t[i..<(i + u.count)]) == u
        }

        mutating func ws() {
            while i < t.count, Self.isWhitespace(t[i]) { i += 1 }
        }

        /// Kotlin's Char.isWhitespace.
        static func isWhitespace(_ u: UInt16) -> Bool {
            guard let s = Unicode.Scalar(u) else { return false }
            return s.properties.isWhitespace || (0x1C...0x1F).contains(u)
        }

        mutating func expect(_ c: Character) throws {
            ws()
            if !at(c) { throw fail() }
            i += 1
        }

        mutating func str() throws -> String {
            try expect("\"")
            var sb: [UInt16] = []
            while true {
                if i >= t.count { throw fail() }
                let c = t[i]; i += 1
                if c == 0x22 { return String(decoding: sb, as: UTF16.self) }
                if c != 0x5C { sb.append(c); continue }
                if i >= t.count { throw fail() }
                let e = t[i]; i += 1
                switch e {
                case 0x6E: sb.append(0x0A) // n
                case 0x74: sb.append(0x09) // t
                case 0x72: sb.append(0x0D) // r
                case 0x62: sb.append(0x08) // b
                case 0x66: sb.append(0x0C) // f
                case 0x75: // u
                    if i + 4 > t.count { throw fail() }
                    guard let v = UInt16(String(decoding: t[i..<(i + 4)], as: UTF16.self), radix: 16) else { throw fail() }
                    sb.append(v); i += 4
                case 0x22, 0x5C, 0x2F: sb.append(e)
                default: throw fail()
                }
            }
        }

        mutating func obj() throws -> JsonMap {
            var out = JsonMap()
            try expect("{"); ws()
            if i >= t.count { throw fail() }
            if at("}") { i += 1; return out }
            while true {
                let k = try str(); try expect(":"); out.put(k, try value()); ws()
                if i >= t.count { throw fail() }
                if at(",") { i += 1 } else { try expect("}"); break }
            }
            return out
        }

        mutating func value() throws -> Any? {
            ws()
            if i >= t.count { throw fail() }
            if at("\"") { return try str() }
            if at("{") { return try obj() }
            if at("[") {
                i += 1; var out: [Any?] = []; ws(); if i >= t.count { throw fail() }
                if at("]") { i += 1; return out }
                while true { out.append(try value()); ws(); if i >= t.count { throw fail() }; if at(",") { i += 1 } else { try expect("]"); break } }
                return out
            }
            if startsWith("true") { i += 4; return true }
            if startsWith("false") { i += 5; return false }
            if startsWith("null") { i += 4; return nil }
            let start = i
            while i < t.count, let s = Unicode.Scalar(t[i]), "+-.eE".unicodeScalars.contains(s) || ("0"..."9").contains(s) { i += 1 }
            let num = String(decoding: t[start..<i], as: UTF16.self)
            if let n = Int(num) { return n }
            // BigDecimal's own grammar: Decimal(string:) alone would also take a number followed by junk.
            if num.wholeMatch(of: Self.decimal) != nil { return Decimal(string: num, locale: Locale(identifier: "en_US_POSIX")).map { $0 as Any } ?? JsonNumber(text: num) }
            throw fail()
        }

        nonisolated(unsafe) static let decimal = try! Regex("[+-]?([0-9]+\\.?[0-9]*|\\.[0-9]+)([eE][+-]?[0-9]+)?")
    }
}
