# Porting the Kotlin tablet app to StyliKit

How the Kotlin code in `android/app/src/main/kotlin/app/styli/ink/` becomes Swift here, so the two can be read side by side and a fix in one is easy to carry to the other. StyliKit holds only what is not a screen: no UIKit, no SwiftUI, no Android. It must build and pass `swift test` on Linux.

## Files

- One Swift file per Kotlin file, with the same base name: `PageModel.kt` becomes `Sources/StyliKit/PageModel.swift`. A Kotlin file that is mostly screen code gives only its logic (state, rules, maths) to StyliKit; the drawing stays for the app.
- One test file per Kotlin test file, same name: `LassoTest.kt` becomes `Tests/StyliKitTests/LassoTest.swift`, class `final class LassoTest: XCTestCase`, each `@Test fun someName()` becomes `func testSomeName()`. Every Kotlin test is ported; a test that cannot be (it needs a screen) is listed in the file's header comment with the reason.
- Tests start with `@testable import StyliKit`, so Kotlin `internal` stays `internal` in Swift. Kotlin's default (public) becomes `public`, because the app is another module.
- The ink format's generated types are in `ink.pb.swift` (regenerate with `make proto-swift`). `ProtoNames.swift` gives them the short names the Kotlin code uses (`PageSet`, `Event`, `Tool`...); the five that clash with Styli's own types are `PbArrowhead`, `PbChartKind`, `PbChartSeries`, `PbLegendPos` and `PbShapeKind`. Proto enum cases drop their prefix: Kotlin `Tool.TOOL_PEN` is Swift `.pen`. Proto messages are structs with `var` fields (no builders).

## Types

| Kotlin | Swift |
| --- | --- |
| `data class` with `val`s, and any `class` whose fields never change and is never compared by identity | `struct` (add `Equatable`/`Hashable` where Kotlin compares or hashes it) |
| a class with `var` fields, or one compared by identity (`===`, `assertSame`, `IdentityHashMap`) | `final class` |
| `object` | a caseless `enum` with `static` members |
| `enum class` | `enum`, cases in lowerCamelCase (`RECT` is `.rect`); a property per case becomes a computed property |
| `sealed interface` / `sealed class` | `enum` with associated values (or a protocol when the cases are big classes) |
| `companion object` | `static` members |
| `Float`, `Double` | `Float`, `Double` (the same one, so the numbers match) |
| `Int`, `Long` | `Int` (64-bit on every Apple device and on Linux) |
| a colour `Int` (0xAARRGGBB) | `UInt32`, as in the ink format, so no colour is negative |
| `List`, `MutableList` | `[T]` (watch for a list shared and changed in two places: Kotlin shares the one object, a Swift array is copied) |
| `Map`, `Set` (`mutableMapOf`, `LinkedHashMap`, `mutableSetOf`) | **Kotlin keeps insertion order; Swift's `Dictionary` and `Set` do not.** Where anything iterates them and the order shows (in output, in a test, in which one wins), keep an array of keys beside the dictionary, or use an array |
| `Pair<A, B>` | a tuple `(A, B)`, or a small struct where it must be `Equatable` or `Hashable` |
| `FloatArray`, `IntArray` | `[Float]`, `[Int]` |
| `String` indices, `substring`, `length` | Kotlin counts UTF-16 units. Where an offset is stored, sent to the core or compared, count UTF-16 too (`s.utf16`); elsewhere `String` is fine |
| `x.roundToInt()` | `x.roundToInt()` from `KotlinCompat.swift` (halves round up, as in Kotlin), never `Int(x.rounded())` |
| `x.toInt()` on a Float | `Int(x)` (both cut towards zero), guarded for NaN and infinity where Kotlin would have given 0 or a clamp |
| `a % b` on Floats | `a.truncatingRemainder(dividingBy: b)` |
| `coerceIn`, `coerceAtLeast`, `coerceAtMost` | the same names, from `KotlinCompat.swift` |
| `require(...)`, `check(...)`, `error(...)` | a thrown error where a test expects the throw, otherwise `precondition` |
| `java.io.File` | `URL` (file URLs) and `FileManager`. Keep every crash-safety step (write beside, then rename; the order of steps) exactly, because the rule is never to lose a note |
| `SecureRandom` | `SystemRandomNumberGenerator` (secure on Apple and Linux) |
| `System.currentTimeMillis()` | `Int(Date().timeIntervalSince1970 * 1000)`, and keep any clock the Kotlin code lets a test pass in |
| coroutines, `Dispatchers.IO`, `Mutex` | plain synchronous functions (the app decides which thread runs them); `NSLock` where the Kotlin code locks |
| `org.json.JSONObject` | `MiniJson` (ported) or `JSONSerialization`, whichever the Kotlin code used |
| KDoc comments | `///` comments with the same words |

## Names

Keep the Kotlin names for types, functions, properties and parameters (Swift labels as Kotlin's named arguments would read), so `m.add(Tool.TOOL_PEN, 0, 40, pts)` becomes `m.add(.pen, 0, 40, pts)`. Do not add global helpers with general names: a helper only one file needs is `private` or `fileprivate`.
- Tests: Tests/StyliKitTests/StyliKitNames.swift names every public StyliKit type, because on macOS Foundation's old Carbon names (Picture) make a bare name ambiguous in the tests. Regenerate it after adding a public type (the command is in the Makefile's apple-names target).
- App: a StyliKit type that shares a SwiftUI name (Shape, Table) is written `StyliKit.Shape` in the app, and SwiftUI's as `SwiftUI.Shape`.
- Core: gomobile gives a Go method that returns (string, error) to Swift as `name(_:error:) -> String`, not as `throws`. apple/Styli/Sources/CoreThrows.swift adds the throwing forms that CoreAPI expects; after adding a method to core/mobile, regenerate it with apple/tools/core_throws.py from the new Mobile.objc.h.
