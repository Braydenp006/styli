// Made by apple/tools/core_throws.py from gomobile's Mobile.objc.h; run it again when core/mobile gains a method.
// Each method is a throwing form of the core's own: gomobile's `name(_:error:)` returns a value and fills an
// NSError, because its result is _Nonnull and so can't be imported as `throws`.
import Foundation
import Stylicore

extension MobileCore {
    public func acceptSuggested(_ v0: String?) throws -> String {
        var e: NSError?
        let r = acceptSuggested(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func aiFlags(_ v0: String?) throws -> String {
        var e: NSError?
        let r = aiFlags(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func clashesJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = clashesJSON(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func conversion(_ v0: String?) throws -> String {
        var e: NSError?
        let r = conversion(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func convertLater(_ v0: String?) throws -> String {
        var e: NSError?
        let r = convertLater(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func convertNow(_ v0: String?) throws -> String {
        var e: NSError?
        let r = convertNow(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func history(_ v0: String?) throws -> String {
        var e: NSError?
        let r = history(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func idForPath(_ v0: String?) throws -> String {
        var e: NSError?
        let r = id(forPath: v0, error: &e)
        if let e { throw e }
        return r
    }
    public func itinEndingJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = itinEndingJSON(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func itinOverviewJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = itinOverviewJSON(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func itinQuizJSON(_ v0: String?, focus v1: String?) throws -> String {
        var e: NSError?
        let r = itinQuizJSON(v0, focus: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func itinerariumJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = itinerariumJSON(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func newItinerarium(_ v0: String?) throws -> String {
        var e: NSError?
        let r = newItinerarium(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func noteHeadingsJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = noteHeadingsJSON(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func noteSectionJSON(_ v0: String?, heading v1: String?) throws -> String {
        var e: NSError?
        let r = noteSectionJSON(v0, heading: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func pairOther(_ v0: String?) throws -> String {
        var e: NSError?
        let r = pairOther(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func related(_ v0: String?) throws -> String {
        var e: NSError?
        let r = related(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func restore(_ v0: String?, vid v1: String?) throws -> String {
        var e: NSError?
        let r = restore(v0, vid: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func restoreTrashed(_ v0: String?) throws -> String {
        var e: NSError?
        let r = restoreTrashed(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func saveItinerarium(_ v0: String?, js v1: String?) throws -> String {
        var e: NSError?
        let r = saveItinerarium(v0, js: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func searchAtrium(_ v0: String?) throws -> String {
        var e: NSError?
        let r = searchAtrium(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func setAiFlag(_ v0: String?, to v1: String?) throws -> String {
        var e: NSError?
        let r = setAiFlag(v0, to: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func setHistory(_ v0: String?, to v1: String?) throws -> String {
        var e: NSError?
        let r = setHistory(v0, to: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func version(_ v0: String?, vid v1: String?) throws -> String {
        var e: NSError?
        let r = version(v0, vid: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func itinerariaJSON() throws -> String {
        var e: NSError?
        let r = itinerariaJSON(&e)
        if let e { throw e }
        return r
    }
    public func missingJSON() throws -> String {
        var e: NSError?
        let r = missingJSON(&e)
        if let e { throw e }
        return r
    }
    public func nexus() throws -> String {
        var e: NSError?
        let r = nexus(&e)
        if let e { throw e }
        return r
    }
    public func notHereJSON() throws -> String {
        var e: NSError?
        let r = notHereJSON(&e)
        if let e { throw e }
        return r
    }
    public func noteIDsJSON() throws -> String {
        var e: NSError?
        let r = noteIDsJSON(&e)
        if let e { throw e }
        return r
    }
    public func pdfPresetsJSON() throws -> String {
        var e: NSError?
        let r = pdfPresetsJSON(&e)
        if let e { throw e }
        return r
    }
    public func storageJSON() throws -> String {
        var e: NSError?
        let r = storageJSON(&e)
        if let e { throw e }
        return r
    }
    public func suggestedJSON() throws -> String {
        var e: NSError?
        let r = suggestedJSON(&e)
        if let e { throw e }
        return r
    }
    public func trashJSON() throws -> String {
        var e: NSError?
        let r = trashJSON(&e)
        if let e { throw e }
        return r
    }
}
