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
    public func addRecordingFile(_ v0: String?, file v1: String?) throws -> String {
        var e: NSError?
        let r = addRecordingFile(v0, file: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func aiFlags(_ v0: String?) throws -> String {
        var e: NSError?
        let r = aiFlags(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func cardsJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = cardsJSON(v0, error: &e)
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
    public func makeAudireFolder(_ v0: String?, name v1: String?) throws -> String {
        var e: NSError?
        let r = makeAudireFolder(v0, name: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func moveNote(_ v0: String?, folder v1: String?) throws -> String {
        var e: NSError?
        let r = moveNote(v0, folder: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func newRecording(_ v0: String?, folder v1: String?) throws -> String {
        var e: NSError?
        let r = newRecording(v0, folder: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func newPath(_ v0: String?) throws -> String {
        var e: NSError?
        let r = newPath(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func pairOther(_ v0: String?) throws -> String {
        var e: NSError?
        let r = pairOther(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func pathJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = pathJSON(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func pathOverviewJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = pathOverviewJSON(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func putCard(_ v0: String?, cardJSON v1: String?, at v2: Int) throws -> String {
        var e: NSError?
        let r = putCard(v0, cardJSON: v1, at: v2, error: &e)
        if let e { throw e }
        return r
    }
    public func addSpoken(_ v0: String?, placeJSON v1: String?, audio v2: String?) throws -> String {
        var e: NSError?
        let r = addSpoken(v0, placeJSON: v1, audio: v2, error: &e)
        if let e { throw e }
        return r
    }
    public func recordingFile(_ v0: String?, audio v1: String?) throws -> String {
        var e: NSError?
        let r = recordingFile(v0, audio: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func recordingsJSON(_ v0: String?) throws -> String {
        var e: NSError?
        let r = recordingsJSON(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func related(_ v0: String?) throws -> String {
        var e: NSError?
        let r = related(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func removeCard(_ v0: String?, cardID v1: String?) throws -> String {
        var e: NSError?
        let r = removeCard(v0, cardID: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func renameNote(_ v0: String?, name v1: String?) throws -> String {
        var e: NSError?
        let r = renameNote(v0, name: v1, error: &e)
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
    public func savePath(_ v0: String?, js v1: String?) throws -> String {
        var e: NSError?
        let r = savePath(v0, js: v1, error: &e)
        if let e { throw e }
        return r
    }
    public func searchAtrium(_ v0: String?) throws -> String {
        var e: NSError?
        let r = searchAtrium(v0, error: &e)
        if let e { throw e }
        return r
    }
    public func searchMeaning(_ v0: String?) throws -> String {
        var e: NSError?
        let r = searchMeaning(v0, error: &e)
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
    public func audireJSON() throws -> String {
        var e: NSError?
        let r = audireJSON(&e)
        if let e { throw e }
        return r
    }
    public func audireSettingsJSON() throws -> String {
        var e: NSError?
        let r = audireSettingsJSON(&e)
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
    public func pathsJSON() throws -> String {
        var e: NSError?
        let r = pathsJSON(&e)
        if let e { throw e }
        return r
    }
    public func speechJSON() throws -> String {
        var e: NSError?
        let r = speechJSON(&e)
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
