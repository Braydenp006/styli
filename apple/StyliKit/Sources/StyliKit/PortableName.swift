// Port of PortableName.kt (and the core's vault.portableName): names Windows can hold too.
import Foundation

public let windowsNameHint = "Windows can't use this name. Avoid names like CON or NUL, the characters < > : \" / \\ | ? *, and a dot or space at the end."

/// True when `name` is a name Windows can hold too, so a synced library never breaks there.
public func isPortableName(_ name: String) -> Bool {
    if name.isEmpty || name.hasSuffix(".") || name.hasSuffix(" ") { return false }
    for u in name.unicodeScalars where u.value < 0x20 || u.value == 0x7f || "<>:\"/\\|?*".unicodeScalars.contains(u) {
        return false
    }
    let stem = String(name.split(separator: ".", maxSplits: 1, omittingEmptySubsequences: false)[0])
        .replacingOccurrences(of: " +$", with: "", options: .regularExpression).uppercased()
    if ["CON", "PRN", "AUX", "NUL"].contains(stem) { return false }
    if stem.count == 4, stem.hasPrefix("COM") || stem.hasPrefix("LPT"), let c = stem.last, "0123456789¹²³".contains(c) { return false }
    return true
}

/// The hint to show under a name field as it is typed, or nil while the name is fine or still blank.
public func portableNameHint(_ name: String) -> String? {
    let t = name.trimmingCharacters(in: .whitespacesAndNewlines)
    return t.isEmpty || isPortableName(t) ? nil : windowsNameHint
}
