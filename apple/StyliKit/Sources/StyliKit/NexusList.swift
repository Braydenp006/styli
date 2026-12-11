import Foundation

// From NexusList.kt: only the rule. NexusList and its rows are a screen and stay with the app.

/// The first [max] notes linked to [i], strongest first, and how many further notes the map links to it.
public func relatedShown(_ m: NexusMap, _ i: Int, max: Int = 6) -> ([Int], Int) {
    let all = m.near(i)
    return (all.prefix(max).map { $0.0 }, all.count - Swift.min(all.count, max))
}
