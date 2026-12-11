import XCTest
@testable import StyliKit

final class FlingTest: XCTestCase {
    private func total(_ vx: Double, _ vy: Double, _ dt: Double, _ seconds: Double) -> (Double, Double) {
        let f = Fling.start(vx, vy)!
        var x = 0.0; var y = 0.0
        var t = 0.0
        while t < seconds - 1e-9 { let (dx, dy) = f.step(dt); x += dx; y += dy; t += dt }
        return (x, y)
    }

    func testASlowReleaseDoesNotGlideAndAFastOneDoes() {
        XCTAssertNil(Fling.start(100.0, 50.0))
        XCTAssertNil(Fling.start(0.0, 0.0))
        XCTAssertNotNil(Fling.start(0.0, -150.0))
        XCTAssertNotNil(Fling.start(-200.0, 100.0)) // either way, any direction
    }

    func testTheDistanceIsTheSameWhateverTheFrameRate() {
        let expected = 2000.0 * Fling.TAU * (1 - exp(-1.0 / Fling.TAU)) // after one second
        for dt in [0.001, 1.0 / 60, 1.0 / 120, 0.05, 0.25] {
            XCTAssertEqual(expected, total(2000.0, 0.0, dt, 1.0).0, accuracy: 1e-6, "dt=\(dt)")
        }
    }

    func testItGoesFurtherForAFasterReleaseAndKeepsItsDirection() {
        let (slow, _) = total(0.0 + 500.0, 0.0, 1.0 / 60, 3.0)
        let (fast, _) = total(1500.0, 0.0, 1.0 / 60, 3.0)
        XCTAssertEqual(3.0, fast / slow, accuracy: 1e-6)
        let (dx, dy) = total(-600.0, 800.0, 1.0 / 60, 3.0)
        XCTAssertTrue(dx < 0 && dy > 0)
        XCTAssertEqual(-0.75, dx / dy, accuracy: 1e-9) // the direction of the flick is kept
        XCTAssertEqual(1000.0 * Fling.TAU * (1 - exp(-3.0 / Fling.TAU)), hypot(dx, dy), accuracy: 1e-6)
    }

    func testItEndsWhenItIsSlowEnough() {
        let f = Fling.start(0.0, -3000.0)!
        XCTAssertFalse(f.done)
        var t = 0.0
        while !f.done && t < 10.0 { _ = f.step(1.0 / 60); t += 1.0 / 60 }
        XCTAssertTrue(f.done)
        XCTAssertTrue((1.0...4.0).contains(t), "it should take a few seconds, not milliseconds or forever: \(t)")
    }

    func testHittingAnEdgeStopsOnlyThatDirection() {
        let f = Fling.start(900.0, 900.0)!
        _ = f.step(0.1)
        f.stopX()
        let (dx, dy) = f.step(0.1)
        XCTAssertEqual(0.0, dx, accuracy: 0.0)
        XCTAssertTrue(dy > 0)
        f.stopY()
        XCTAssertTrue(f.done)
    }

    func testIntensityScalesHowFarItCarriesAndZeroDoesNotGlide() {
        let normal = total(1000.0, 0.0, 1.0 / 60, 20.0).0 // long enough for every glide to have finished
        func far(_ intensity: Double) -> Double {
            let f = Fling.start(1000.0, 0.0, intensity)!
            var x = 0.0
            for _ in 0..<1200 { x += f.step(1.0 / 60).0 }
            return x
        }
        XCTAssertEqual(normal, far(1.0), accuracy: 1e-9)
        XCTAssertEqual(2.0, far(2.0) / normal, accuracy: 1e-3) // twice the intensity, twice the distance
        XCTAssertEqual(0.5, far(0.5) / normal, accuracy: 1e-3)
        XCTAssertNil(Fling.start(5000.0, 0.0, 0.0))
        XCTAssertNil(Fling.start(5000.0, 0.0, -1.0))
    }

    func testAGlideCanBeBentToEndOnATarget() {
        let tau = Fling.TAU
        // A release at 1000 px/s would carry 350 px; the page edge is 300 px that way.
        let v = Fling.landing(0.0, 1000.0, tau, 300.0)
        XCTAssertEqual(300.0, v * tau, accuracy: 1e-9)
        XCTAssertEqual(-1000.0, Fling.landing(0.0, -1000.0, tau, 300.0), accuracy: 0.0) // the other way: left alone
        XCTAssertEqual(1000.0, Fling.landing(0.0, 1000.0, tau, nil), accuracy: 0.0) // no target
        XCTAssertEqual(1000.0, Fling.landing(0.0, 1000.0, tau, 50.0), accuracy: 0.0) // would need less than 0.4 of the speed: left alone
        XCTAssertEqual(1000.0, Fling.landing(0.0, 1000.0, tau, 1500.0), accuracy: 0.0) // or more than 2.2 times
        // Played through the real glide, it ends where it was aimed.
        let f = Fling.start(v, 0.0)!
        var x = 0.0
        while !f.done { x += f.step(1.0 / 60).0 }
        XCTAssertEqual(300.0, x, accuracy: 15.0) // within the last bit that dies below the stop speed
    }
}
