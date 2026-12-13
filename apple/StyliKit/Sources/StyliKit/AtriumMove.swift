import Foundation

// From AtriumMove.kt. Moving the atrium, and replacing one that is gone (docs/ATRIUM-HANDOVER.md), as this device sees it. A
// move the old atrium signed is followed by the core without asking; while the atrium moves, what changes here waits. An
// atrium that replaces a lost one is confirmed once on one device with its words (this device can be that device), and
// every other device follows only after the person's tap.

/// Where the atrium stands, from the core's status: [moving] while it moves to [movingTo], and a new atrium to follow.
public struct AtriumMove: Equatable, Sendable {
    /// A new atrium, confirmed by another of this person's devices ([by]), that this device follows after a tap.
    public struct Offer: Equatable, Sendable {
        public var name: String, by: String, at: String, handover: Bool
        public init(name: String, by: String, at: String, handover: Bool) { self.name = name; self.by = by; self.at = at; self.handover = handover }
    }

    public let moving: Bool
    public let movingTo: String
    public let offer: Offer?

    public init(moving: Bool, movingTo: String, offer: Offer?) { self.moving = moving; self.movingTo = movingTo; self.offer = offer }

    public static let NONE = AtriumMove(moving: false, movingTo: "", offer: nil)

    /// The line Settings, Sync shows, or "" when there is nothing to say.
    public func line() -> String {
        if moving { return "Your atrium is moving to \(movingTo). What you change here waits, and syncs once it has." }
        if let o = offer, !o.handover { return Self.followText(o) }
        return ""
    }

    /// Whether to ask the person to follow a new atrium. A signed move is followed without asking.
    public var asks: Bool { !moving && offer != nil && offer?.handover == false }

    /// Reads the core's status JSON (Core.status): its "handover" and "moved" parts.
    public static func parse(_ json: String) -> AtriumMove {
        guard let m = try? MiniJson.parse(json) else { return NONE }
        let h = m["handover"] as? JsonMap
        let phase = h?["phase"] as? String ?? ""
        return AtriumMove(moving: phase == "moving" || phase == "copying", movingTo: h?["to_name"] as? String ?? "", offer: offer(m["moved"] ?? nil))
    }

    /// Reads Core.movedAtrium's answer, {"moved": offer or null}.
    public static func parseOffer(_ json: String) -> Offer? {
        guard let m = try? MiniJson.parse(json) else { return nil }
        return offer(m["moved"] ?? nil)
    }

    private static func offer(_ v: Any?) -> Offer? {
        guard let o = v as? JsonMap else { return nil }
        return Offer(name: o["name"] as? String ?? "", by: o["by"] as? String ?? "", at: o["at"] as? String ?? "", handover: o["handover"] as? Bool == true)
    }

    public static func followText(_ o: Offer) -> String {
        let by = o.by.isEmpty ? "another of your devices" : o.by
        let at = !o.at.isEmpty && !o.at.hasPrefix("0001-") ? " \(relativeTimeText(o.at))" : ""
        return "Your atrium moved to \(o.name), confirmed by \(by)\(at). Follow it?"
    }
}
