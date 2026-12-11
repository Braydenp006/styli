// Ported from ExprParser.kt.

import Foundation

/// A formula in x, such as "sin(x) / x" or "2x^2 - 3", read and evaluated by hand (nothing is ever run as code).
/// It knows + - * / ^ and brackets, a missing times sign ("2x", "2(x+1)", "x(x-1)"), the constants pi and e, and
/// sin cos tan asin acos atan sinh cosh tanh sqrt abs ln log (base 10) log2 exp floor ceil round sign. Case does not matter.
public struct Formula {
    private let node: (Double) -> Double

    private init(_ node: @escaping (Double) -> Double) { self.node = node }

    /// The value at [x]; NaN or infinite where the formula has none (a division by zero, the square root of a negative number).
    public func at(_ x: Double) -> Double { node(x) }

    private static let FUNCTIONS: [String: (Double) -> Double] = [
        "sin": { sin($0) }, "cos": { cos($0) }, "tan": { tan($0) }, "asin": { asin($0) }, "acos": { acos($0) }, "atan": { atan($0) },
        "sinh": { sinh($0) }, "cosh": { cosh($0) }, "tanh": { tanh($0) }, "sqrt": { sqrt($0) }, "abs": { abs($0) }, "ln": { log($0) },
        "log": { log10($0) }, "log2": { v in log(v) / log(2.0) }, "exp": { exp($0) }, "floor": { floor($0) }, "ceil": { ceil($0) },
        "round": { v in v.rounded(.toNearestOrEven) }, "sign": { v in v.isNaN || v == 0 ? v : (v > 0 ? 1.0 : -1.0) },
    ]

    /// Math.E and kotlin.math.PI.
    private static let E = 2.718281828459045
    private static let PI = Double.pi

    /// The formula in [text], or null if it is empty or not a formula (a bracket left open, an unknown word, a missing number).
    public static func parse(_ text: String) -> Formula? {
        let p = Parser(Array(text.lowercased().filter { !$0.isWhitespace }))
        do {
            let node = try p.expression()
            return p.atEnd() ? Formula(node) : nil
        } catch {
            return nil
        }
    }

    private struct BadFormula: Error { let at: Int }

    // The Kotlin parser walks UTF-16 chars; this walks Characters. Anything outside ASCII fails to parse either way.
    private final class Parser {
        let s: [Character]
        var i = 0
        init(_ s: [Character]) { self.s = s }

        func atEnd() -> Bool { i >= s.count }
        private func peek() -> Character { i < s.count ? s[i] : "\u{0}" }
        private func at(_ j: Int) -> Character? { j >= 0 && j < s.count ? s[j] : nil }
        private func fail() -> BadFormula { BadFormula(at: i) }
        private static func isDigit(_ c: Character) -> Bool { c.isASCII && c.isNumber }

        func expression() throws -> (Double) -> Double {
            var left = try term()
            while peek() == "+" || peek() == "-" {
                let plus = s[i] == "+"; i += 1
                let l = left; let r = try term()
                left = plus ? { x in l(x) + r(x) } : { x in l(x) - r(x) }
            }
            return left
        }

        private func startsFactor() -> Bool { Parser.isDigit(peek()) || peek() == "." || peek().isLetter || peek() == "(" }

        private func term() throws -> (Double) -> Double {
            var left = try unary()
            while true {
                let c = peek()
                let l = left
                if c == "*" { i += 1; let r = try unary(); left = { x in l(x) * r(x) } }
                else if c == "/" { i += 1; let r = try unary(); left = { x in l(x) / r(x) } }
                else if startsFactor() { let r = try power(); left = { x in l(x) * r(x) } } // "2x", "2(x+1)", "x(x-1)"
                else { return left }
            }
        }

        private func unary() throws -> (Double) -> Double {
            if peek() == "-" { i += 1; let u = try unary(); return { x in -u(x) } }
            if peek() == "+" { i += 1; return try unary() }
            return try power()
        }

        // ^ binds tighter than a minus in front, and to the right: -2^2 is -4 and 2^3^2 is 2^9
        private func power() throws -> (Double) -> Double {
            let base = try atom()
            if peek() == "^" { i += 1; let e = try unary(); return { x in pow(base(x), e(x)) } }
            return base
        }

        private func atom() throws -> (Double) -> Double {
            let c = peek()
            if c == "(" {
                i += 1
                let e = try expression()
                if peek() != ")" { throw fail() }
                i += 1
                return e
            }
            if Parser.isDigit(c) || c == "." { return try number() }
            if c.isLetter {
                let start = i
                while peek().isLetter { i += 1 }
                var word = String(s[start..<i])
                if Parser.isDigit(peek()) { // log2
                    var j = i; while j < s.count && Parser.isDigit(s[j]) { j += 1 }
                    if FUNCTIONS[word + String(s[i..<j])] != nil { word += String(s[i..<j]); i = j }
                }
                if word == "x" { return { x in x } }
                if word == "pi" { return { _ in PI } }
                if word == "e" { return { _ in E } }
                guard let f = FUNCTIONS[word] else { // "xpi", "2xe": letters run together are separate factors
                    i = start
                    return try single()
                }
                if peek() != "(" { throw fail() }
                i += 1
                let arg = try expression()
                if peek() != ")" { throw fail() }
                i += 1
                return { x in f(arg(x)) }
            }
            throw fail()
        }

        /// One letter that is x, or pi / e at the front of a run of letters.
        private func single() throws -> (Double) -> Double {
            if at(i) == "p" && at(i + 1) == "i" { i += 2; return { _ in PI } }
            let c = s[i]
            if c == "x" { i += 1; return { x in x } }
            if c == "e" { i += 1; return { _ in E } }
            throw fail()
        }

        private func number() throws -> (Double) -> Double {
            let start = i
            while Parser.isDigit(peek()) || peek() == "." { i += 1 }
            // an exponent such as 1e-3, but not the constant e ("2e" is 2 times e)
            if peek() == "e" && (at(i + 1).map(Parser.isDigit) == true || ((at(i + 1) == "-" || at(i + 1) == "+") && at(i + 2).map(Parser.isDigit) == true)) {
                i += 2
                while Parser.isDigit(peek()) { i += 1 }
            }
            guard let v = Double(String(s[start..<i])) else { throw fail() }
            return { _ in v }
        }
    }
}
