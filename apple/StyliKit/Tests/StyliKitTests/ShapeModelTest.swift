// Ported from ShapeModelTest.kt.

import XCTest
@testable import StyliKit

fileprivate extension PageModel {
    func rect(_ x: Float = 0) -> Shape { addShape { ShapePreset.rectangle.make($0, x, 0, 1000, 1000) } }
    func stroke() -> String { add(.pen, 0xFF000000, 40, [Pt(0, 0, 0, 1), Pt(100, 0, 5, 1)]).id }
}

fileprivate func isZMoved(_ e: Ev) -> Bool { if case .zMoved = e { return true } else { return false } }
fileprivate func isShapeSet(_ e: Ev) -> Bool { if case .shapeSet = e { return true } else { return false } }
fileprivate func isShapeRemoved(_ e: Ev) -> Bool { if case .shapeRemoved = e { return true } else { return false } }
fileprivate func isConnectorRemoved(_ e: Ev) -> Bool { if case .connectorRemoved = e { return true } else { return false } }
fileprivate func isFillRemoved(_ e: Ev) -> Bool { if case .fillRemoved = e { return true } else { return false } }

final class ShapeModelTest: XCTestCase {
    private let ring: [(Float, Float)] = [(0, 0), (100, 0), (100, 100)]

    func testLayersPlaceNewThingsByKind() {
        let m = PageModel()
        let s = m.stroke()
        let sh = m.rect()
        let f = m.addFill(0x99FFEB3B, [ring])!
        let c = m.addConnector { Connector($0, End(sh.id), End(nil, 0, 5000, 0)) }
        XCTAssertEqual([f.id, s, sh.id, c.id], m.order)
        XCTAssertFalse(m.log.contains(where: isZMoved)) // the plain rules give exactly that
    }

    func testAddEditDeleteUndo() {
        let m = PageModel()
        let sh = m.rect()
        XCTAssertTrue(m.setShape(sh.copy(fill: 0xFF00FF00, text: "hi")))
        XCTAssertEqual("hi", m.shapeOf(sh.id)!.text)
        XCTAssertEqual(2, m.log.filter(isShapeSet).count)
        XCTAssertTrue(m.delete([sh.id]))
        XCTAssertNil(m.shapeOf(sh.id))
        XCTAssertTrue(isShapeRemoved(m.log.last!))
        m.undo()
        XCTAssertEqual("hi", m.shapeOf(sh.id)!.text)
        XCTAssertEqual([sh.id], m.order)
        m.undo(); m.undo()
        XCTAssertTrue(m.shapes.isEmpty && m.order.isEmpty)
        XCTAssertFalse(m.setShape(sh)) // gone
    }

    func testTransformMovesScalesAndTurnsShapes() {
        let m = PageModel()
        let sh = m.rect()
        let f = m.addFill(0xFF000000, [ring])!
        XCTAssertTrue(m.transform([sh.id, f.id], Affine.scaleAbout(2.0, 0.0, 0.0)))
        let s = m.shapeOf(sh.id)!
        XCTAssertEqual(2000, s.width, accuracy: 0.01)
        XCTAssertEqual(40, s.lineWidth, accuracy: 0) // line widths are not scaled
        XCTAssertEqual(200, m.fillOf(f.id)!.rings[0][1].0, accuracy: 0.01)
        XCTAssertTrue(m.transform([sh.id], Affine.rotateAbout(Double.pi / 2, 0.0, 0.0)))
        XCTAssertEqual(Float(Double.pi / 2), m.shapeOf(sh.id)!.angle, accuracy: 0.001)
    }

    func testAFreeConnectorEndMovesButAnAttachedOneFollowsItsShape() {
        let m = PageModel()
        let sh = m.rect()
        let c = m.addConnector { Connector($0, End(sh.id), End(nil, 0, 3000, 0)) }
        m.transform([c.id], Affine.translate(0.0, 500.0))
        let after = m.connectorOf(c.id)!
        XCTAssertEqual(sh.id, after.from.shape)
        XCTAssertEqual(500, after.to.y, accuracy: 0.01)
    }

    func testDeletingAShapeFreesTheConnectorsEnd() {
        let m = PageModel()
        let a = m.rect(0)
        let b = m.rect(3000)
        let c = m.addConnector { Connector($0, End(a.id), End(b.id)) }
        let (before, _) = m.connectorOf(c.id)!.resolve(m.shapeOf)
        XCTAssertTrue(m.delete([a.id]))
        let now = m.connectorOf(c.id)!
        XCTAssertNil(now.from.shape)
        XCTAssertTrue(before == (now.from.x, now.from.y)) // it stayed where it was
        XCTAssertEqual(b.id, now.to.shape)
        m.undo()
        XCTAssertEqual(a.id, m.connectorOf(c.id)!.from.shape)
        XCTAssertNotNil(m.shapeOf(a.id))
    }

    func testDeletingAConnectorAndAFillWorks() {
        let m = PageModel()
        let c = m.addConnector { Connector($0, End(nil, 0, 0, 0), End(nil, 0, 10, 10)) }
        let f = m.addFill(1, [ring])!
        XCTAssertTrue(m.delete([c.id, f.id]))
        XCTAssertTrue(m.connectors.isEmpty && m.fills.isEmpty && m.order.isEmpty)
        XCTAssertTrue(m.log.contains(where: isConnectorRemoved) && m.log.contains(where: isFillRemoved))
    }

    func testFillsAreRecolouredWholeAndNeedARing() {
        let m = PageModel()
        XCTAssertNil(m.addFill(1, []))
        XCTAssertNil(m.addFill(1, [[(0, 0), (1, 1)]])) // two points is not an area
        let f = m.addFill(1, [ring])!
        XCTAssertTrue(m.setFills([f.copy(color: 2)]))
        XCTAssertEqual(2, m.fillOf(f.id)!.color)
    }

    func testTheLayerCommandsReachShapes() {
        let m = PageModel()
        let a = m.rect(); let s = m.stroke()
        XCTAssertTrue(m.arrange([a.id], .front))
        XCTAssertEqual([s, a.id], m.order)
        XCTAssertTrue(m.log.contains(where: isZMoved))
    }

    func testScalingAConnectorScalesItsBend() {
        let m = PageModel()
        let c = m.addConnector { Connector($0, End(nil, 0, 0, 0), End(nil, 0, 1000, 0), route: .curve, bend: 100) }
        m.transform([c.id], Affine.scaleAbout(2.0, 0.0, 0.0))
        XCTAssertEqual(200, m.connectorOf(c.id)!.bend, accuracy: 0.01)
        XCTAssertEqual(2000, m.connectorOf(c.id)!.to.x, accuracy: 0.01)
    }

    func testMovingAConnectorMovesItsBendPoints() {
        let m = PageModel()
        let c = m.addConnector { Connector($0, End(nil, 0, 0, 0), End(nil, 0, 1000, 0), via: [(500, 300)]) }
        m.transform([c.id], Affine.translate(100.0, 50.0))
        XCTAssertTrue((600, 350) == m.connectorOf(c.id)!.via[0])
    }
}
