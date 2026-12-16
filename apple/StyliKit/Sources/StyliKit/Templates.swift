import Foundation

// Templates and today's note (Templates.kt): the folder names, and filling in a Markdown template.

/// The top level folder whose files are the templates (this never makes it: the reader does).
public let TEMPLATES_FOLDER = "Templates"
/// The top level folder today's note goes in (made the first time one is opened).
public let DAILY_FOLDER = "Daily"

private func parts(_ millis: Int, _ zone: TimeZone) -> DateComponents {
    var cal = Calendar(identifier: .gregorian); cal.timeZone = zone
    return cal.dateComponents([.year, .month, .day, .hour, .minute], from: Date(timeIntervalSince1970: Double(millis) / 1000))
}

/// [millis] as YYYY-MM-DD in [zone].
public func isoDate(_ millis: Int, _ zone: TimeZone = .current) -> String {
    let c = parts(millis, zone)
    return String(format: "%04d-%02d-%02d", c.year!, c.month!, c.day!)
}

/// [millis] as HH:MM, 24-hour, in [zone].
public func hourMinute(_ millis: Int, _ zone: TimeZone = .current) -> String {
    let c = parts(millis, zone)
    return String(format: "%02d:%02d", c.hour!, c.minute!)
}

/// [text] with every {{title}}, {{date}} and {{time}} filled in; nothing else changes.
public func fillTemplate(_ text: String, title: String, date: String, time: String) -> String {
    text.replacingOccurrences(of: "{{title}}", with: title).replacingOccurrences(of: "{{date}}", with: date).replacingOccurrences(of: "{{time}}", with: time)
}

/// Today's note: [template] filled in with the date, or a bare title line when there is no template.
public func dailyText(_ template: String?, _ millis: Int, _ zone: TimeZone = .current) -> String {
    let date = isoDate(millis, zone)
    guard let template, !template.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return "# \(date)\n\n" }
    return fillTemplate(template, title: date, date: date, time: hourMinute(millis, zone))
}
