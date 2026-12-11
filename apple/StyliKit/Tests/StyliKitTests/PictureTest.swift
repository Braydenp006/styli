// Ported from PictureTest.kt.

import XCTest
@testable import StyliKit

fileprivate let sha = String(repeating: "ab", count: 32)

fileprivate extension PageModel {
    func pic(_ srcW: Int = 4000, _ srcH: Int = 3000) -> Picture {
        addPicture { Picture.placed($0, "\(sha).jpg", sha, srcW, srcH, Float(Int32(bitPattern: self.page.width)), Float(Int32(bitPattern: self.page.height))) }
    }
    func stroke() -> String { add(.pen, 0xFF000000, 40, [Pt(0, 0, 0, 1), Pt(100, 0, 5, 1)]).id }
}

fileprivate func isPictureSet(_ e: Ev) -> Bool { if case .pictureSet = e { return true } else { return false } }
fileprivate func isPictureRemoved(_ e: Ev) -> Bool { if case .pictureRemoved = e { return true } else { return false } }
fileprivate func isZMoved(_ e: Ev) -> Bool { if case .zMoved = e { return true } else { return false } }

final class PictureTest: XCTestCase {
    func testANewPictureIsCentredSixtyPercentAcrossAndKeepsItsShape() {
        let p = Picture.placed("i", "f.jpg", sha, 4000, 3000, 21000, 29700)
        XCTAssertEqual(12600, p.width, accuracy: 0.01)
        XCTAssertEqual(9450, p.height, accuracy: 0.01)
        XCTAssertEqual((21000 - p.width) / 2, p.x, accuracy: 0.01)
        XCTAssertEqual((29700 - p.height) / 2, p.y, accuracy: 0.01)
        // a tall picture is limited by the page's height instead
        let t = Picture.placed("i", "f.jpg", sha, 1000, 8000, 21000, 29700)
        XCTAssertEqual(29700 * Float(0.6), t.height, accuracy: 0.01)
        XCTAssertEqual(t.height / 8, t.width, accuracy: 0.01)
    }

    func testAddGoesOnTopLogsOnceAndUndoRemovesIt() {
        let m = PageModel()
        let s = m.stroke()
        let p = m.pic()
        XCTAssertEqual([s, p.id], m.order)
        XCTAssertEqual(p, m.pictureOf(p.id))
        XCTAssertTrue(m.log.contains { if case .pictureSet(let q) = $0 { return q.id == p.id } else { return false } })
        XCTAssertFalse(m.log.contains(where: isZMoved)) // the plain rules give exactly that
        m.log.removeAll()
        XCTAssertTrue(m.undo())
        XCTAssertNil(m.pictureOf(p.id))
        XCTAssertEqual([s], m.order)
        XCTAssertEqual([Ev.pictureRemoved(p.id)], m.log) // an undo is written as the opposite event
        XCTAssertTrue(m.redo())
        XCTAssertNotNil(m.pictureOf(p.id))
    }

    func testMovingResizingAndTurningTransformsTheBox() {
        let m = PageModel()
        let p = m.pic()
        let map = Affine.translate(100.0, 200.0)
        XCTAssertTrue(m.transform([p.id], map))
        let q = m.pictureOf(p.id)!
        XCTAssertEqual(p.x + 100, q.x, accuracy: 0.01)
        XCTAssertEqual(p.y + 200, q.y, accuracy: 0.01)
        XCTAssertEqual(p.width, q.width, accuracy: 0.001)
        let big = Affine(2.0, 0.0, 0.0, 2.0, 0.0, 0.0)
        m.transform([p.id], big)
        XCTAssertEqual(p.width * 2, m.pictureOf(p.id)!.width, accuracy: 0.01)
        XCTAssertEqual(p.height * 2, m.pictureOf(p.id)!.height, accuracy: 0.01)
        XCTAssertTrue(m.undo()); XCTAssertTrue(m.undo())
        XCTAssertEqual(p, m.pictureOf(p.id))
    }

    func testDeleteAndUndo() {
        let m = PageModel()
        let p = m.pic()
        XCTAssertTrue(m.delete([p.id]))
        XCTAssertTrue(m.pictures.isEmpty)
        XCTAssertTrue(m.order.isEmpty)
        XCTAssertTrue(isPictureRemoved(m.log.last!))
        XCTAssertTrue(m.undo())
        XCTAssertEqual(p, m.pictureOf(p.id))
        XCTAssertEqual([p.id], m.order)
    }

    func testTheEraserNeverTouchesAPicture() {
        let m = PageModel()
        let p = m.pic()
        let at = p.toPage(p.width / 2, p.height / 2)
        _ = m.erase(at.0, at.1, 5000, partial: false)
        m.endErase()
        XCTAssertEqual([p], m.pictures)
    }

    func testACropHidesPartOfTheFileAndKeepsWhatShowsWhereItWas() {
        let p = Picture("i", 1000, 2000, 4000, 3000, "f.jpg", sha, 400, 300)
        let c = p.cropped(0.25, 0.5, 0.5, 0.5)
        XCTAssertEqual(p.unitsPerPixel, c.unitsPerPixel, accuracy: 1e-4) // never stretched
        XCTAssertEqual(2000, c.width, accuracy: 0.01)
        XCTAssertEqual(1500, c.height, accuracy: 0.01)
        // the crop's top left corner is where that spot of the file was
        XCTAssertEqual(1000 + 0.25 * 4000, c.x, accuracy: 0.01)
        XCTAssertEqual(2000 + 0.5 * 3000, c.y, accuracy: 0.01)
        XCTAssertTrue(c.isCropped)
        // widening again gives back what was hidden, exactly where it was
        let back = c.uncropped()
        XCTAssertEqual(p.x, back.x, accuracy: 0.01); XCTAssertEqual(p.y, back.y, accuracy: 0.01)
        XCTAssertEqual(p.width, back.width, accuracy: 0.01); XCTAssertEqual(p.height, back.height, accuracy: 0.01)
        XCTAssertFalse(back.isCropped)
    }

    func testACropOfATurnedPictureMovesAlongItsOwnSides() {
        let p = Picture("i", 0, 0, 1000, 1000, "f.jpg", sha, 100, 100, angle: Float(Double.pi / 2))
        let c = p.cropped(0.5, 0, 0.5, 1) // the left half is hidden
        // turned a quarter, the picture's left edge is its top; its own x axis points down the page
        XCTAssertEqual(0, c.x, accuracy: 0.5)
        XCTAssertEqual(500, c.y, accuracy: 0.5)
    }

    func testACropIsKeptInsideTheFileAndNeverTooSmall() {
        let p = Picture("i", 0, 0, 1000, 1000, "f.jpg", sha, 100, 100)
        let a = p.cropped(0.9, 0.9, 0.5, 0.5) // would run off the file: slides back in
        XCTAssertEqual(0.5, a.cropX, accuracy: 1e-6); XCTAssertEqual(0.5, a.cropW, accuracy: 1e-6)
        let b = p.cropped(0, 0, 0, 0)
        XCTAssertEqual(Picture.MIN_CROP, b.cropW, accuracy: 1e-6)
    }

    func testTheStoreKeepsEachFileOnceByItsHash() {
        let s = PictureStore()
        let a = s.put(Data([1, 2, 3]))
        XCTAssertEqual(64, a.count)
        XCTAssertEqual(a, s.put(Data([1, 2, 3])))
        XCTAssertEqual(1, s.size)
        XCTAssertEqual(Data([1, 2, 3]), s.get(a))
        XCTAssertNil(s.get("00"))
        // the well-known SHA-256 of "abc"
        XCTAssertEqual("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", s.put(Data("abc".utf8)))
    }

    func testALoopSelectsAPictureMostlyInsideItAndATapInsideItPicks() {
        let p = Picture("i", 1000, 1000, 2000, 1000, "f.jpg", sha, 200, 100)
        let round: [Float] = [900, 900, 3100, 900, 3100, 2100, 900, 2100]
        XCTAssertEqual(["i"], LassoGeometry.selectedPictures([p], round))
        let half: [Float] = [900, 900, 1900, 900, 1900, 2100, 900, 2100] // under half of it
        XCTAssertTrue(LassoGeometry.selectedPictures([p], half).isEmpty)
        XCTAssertTrue(p.contains(2000, 1500)); XCTAssertFalse(p.contains(500, 500))
        let turned = p.copy(angle: Float(Double.pi / 2))
        XCTAssertTrue(turned.contains(500, 1500)) // turned a quarter about its top left: it hangs down on the left
    }

    func testAClipCarriesPicturesAndPastingGivesThemNewIds() {
        let m = PageModel()
        let p = m.pic()
        let clip = Clip.of("c", m, [p.id]) { id in
            m.pictureOf(id).map { pic in
                let c = pic.corners()
                return Box(Double(c.map { $0.0 }.min()!), Double(c.map { $0.1 }.min()!), Double(c.map { $0.0 }.max()!), Double(c.map { $0.1 }.max()!))
            }
        }!
        XCTAssertEqual(1, clip.pictures.count)
        XCTAssertEqual(0, clip.pictures[0].x, accuracy: 0.01) // moved so the group's corner is the origin
        let n = PageModel()
        let ids = n.paste(clip, 500, 600)
        XCTAssertEqual(1, ids.count)
        XCTAssertEqual(1, n.pictures.count)
        let q = n.pictures[0]
        XCTAssertTrue(q.id != p.id)
        XCTAssertEqual(p.sha, q.sha)
        XCTAssertEqual(500, q.x, accuracy: 0.01); XCTAssertEqual(600, q.y, accuracy: 0.01)
        XCTAssertEqual(p.width, q.width, accuracy: 0.01)
        XCTAssertEqual([q.id], n.order)
    }

    func testDraggingAHandleMovesOnlyThatEdgeAndTheRestStaysPut() {
        let p = Picture("i", 1000, 1000, 4000, 2000, "f.jpg", sha, 400, 200)
        // the right middle handle dragged in to a quarter of the width
        let a = p.cropDragged(5, 2000, 1500)
        XCTAssertEqual(0, a.cropX, accuracy: 1e-6); XCTAssertEqual(0.25, a.cropW, accuracy: 1e-6)
        XCTAssertEqual(1000, a.x, accuracy: 0.01); XCTAssertEqual(1000, a.y, accuracy: 0.01) // the top left did not move
        XCTAssertEqual(1000, a.width, accuracy: 0.01); XCTAssertEqual(2000, a.height, accuracy: 0.01)
        // then the top left corner dragged in: both its edges move, the bottom right stays where it is on the page
        let b = a.cropDragged(0, 1500, 1500)
        XCTAssertEqual(0.125, b.cropX, accuracy: 1e-6); XCTAssertEqual(0.25, b.cropY, accuracy: 1e-6)
        XCTAssertEqual(a.toPage(a.width, a.height).0, b.toPage(b.width, b.height).0, accuracy: 0.01)
        XCTAssertEqual(a.toPage(a.width, a.height).1, b.toPage(b.width, b.height).1, accuracy: 0.01)
        // dragging past the opposite edge stops a little short of it; past the file stops at the file
        let c = p.cropDragged(7, 99999, 0)
        XCTAssertEqual(1 - Picture.MIN_CROP, c.cropX, accuracy: 1e-6)
        let d = p.cropDragged(4, 0, -99999)
        XCTAssertEqual(0, d.cropY, accuracy: 1e-6); XCTAssertEqual(1, d.cropH, accuracy: 1e-6)
    }

    func testACropIsOneUndoStepAndWritesTheWholePicture() {
        let m = PageModel()
        let p = m.pic()
        m.log.removeAll()
        XCTAssertTrue(m.setPicture(p.cropped(0.1, 0.1, 0.5, 0.5)))
        XCTAssertEqual(1, m.log.filter(isPictureSet).count)
        XCTAssertTrue(m.undo())
        XCTAssertEqual(p, m.pictureOf(p.id))
        XCTAssertTrue(m.redo())
        XCTAssertEqual(0.5, m.pictureOf(p.id)!.cropW, accuracy: 1e-6)
    }
}
