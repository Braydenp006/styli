import Foundation

// From PairOther.kt: only the rules. PairOtherSettings is a screen and stays with the app.
// Pairing a new device from this one, when the atrium lets it ("Can pair new devices", see "Pairing from an app already
// paired" in DESIGN.md): this device stands in for the atrium's screen.

/// How the atrium's side of a pairing stands, from the core's PairOther.
public struct OtherPairing: Equatable {
    public var phase = "idle"
    public var words = ""
    public var expires = ""
    public var deviceName = ""
    public var emoji: [Emoji] = []
    public var atriumApproved = false
    public var reason = ""
    public var turnedAway: [String] = []

    public struct Emoji: Equatable {
        public let char: String
        public let name: String
    }

    public init() {}

    public static let IDLE = OtherPairing()

    /// The start of the core's answer to a device without "Can pair new devices": the section then stays hidden.
    public static let NOT_ALLOWED = "this device can't pair new devices"

    /// A pairing whose words or emoji are still up.
    public var underway: Bool { ["waiting", "checking", "comparing"].contains(phase) }

    public static func parse(_ json: String) -> OtherPairing {
        var p = OtherPairing()
        guard let m = (try? JSONSerialization.jsonObject(with: Data(json.utf8))) as? [String: Any] else { return p }
        p.phase = m["phase"] as? String ?? "idle"
        p.words = (m["words"] as? String ?? "").replacingOccurrences(of: "-", with: " ")
        p.expires = m["expires"] as? String ?? ""
        p.deviceName = m["device_name"] as? String ?? ""
        p.emoji = (m["emoji"] as? [[String: Any]] ?? []).map { Emoji(char: $0["char"] as? String ?? "", name: $0["name"] as? String ?? "") }
        p.atriumApproved = m["atrium_approved"] as? Bool ?? false
        p.reason = m["reason"] as? String ?? ""
        p.turnedAway = m["turned_away"] as? [String] ?? []
        return p
    }
}
