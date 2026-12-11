import Foundation

// From ItinerariumScreen.kt: only the rules. The ItinerariumScreen itself is a screen and stays with the app.

/// The folder a path file sits in, with " / " between its parts and "" at the top.
public func itinPlace(_ path: String) -> String {
    guard let slash = path.lastIndex(of: "/") else { return "" }
    return path[..<slash].split(separator: "/", omittingEmptySubsequences: false).filter { !$0.isEmpty }.joined(separator: " / ")
}

/// A suggested step as the list shows it: its title, then its note when it has one.
public func suggestedStepText(_ s: SyncCore.SuggestedStep) -> String {
    s.title + (s.note.allSatisfy { $0.isWhitespace } ? "" : " — " + s.note.trimmingCharacters(in: .whitespacesAndNewlines))
}
