import Foundation

// Not ported from one Kotlin file: the pieces of Ink/SumUp.kt that make the summing up, apart from the core call, which the
// state classes make through CoreAPI (see LibraryModel's sumUp). The reader writes plain lines, one sentence each; the note
// keeps them as Markdown, one line a paragraph, with a link back to where it came from.

/// A name that is safe as a file name everywhere: the characters Windows and macOS refuse become "-", as does every
/// character below 0x20 (a control character); trailing dots and spaces go, and nothing left is "Untitled".
public func fileSafe(_ name: String) -> String {
    var out = ""
    for scalar in name.unicodeScalars {
        if scalar.value < 0x20 || "<>:\"/\\|?*".unicodeScalars.contains(scalar) { out.append("-") } else { out.unicodeScalars.append(scalar) }
    }
    while let last = out.last, last == "." || last == " " { out.removeLast() }
    return out.isEmpty ? "Untitled" : out
}

/// The name of the note a summing up of [name] goes in.
public func summaryName(_ name: String) -> String { "Summary of " + fileSafe(name) }

/// The Markdown of a summing up: its heading, the reader's lines one paragraph each, and where it came from.
public func summaryMarkdown(_ name: String, _ sourceLine: String, _ text: String) -> String {
    let body = text.split(separator: "\n", omittingEmptySubsequences: false)
        .map { $0.trimmingCharacters(in: .whitespaces) }
        .filter { !$0.isEmpty }
        .joined(separator: "\n\n")
    return "# Summary of " + name + "\n\n" + body + "\n\n" + sourceLine + "\n"
}
