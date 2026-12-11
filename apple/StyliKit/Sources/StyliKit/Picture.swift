import Foundation

/// A picture on a page. The pixels are not here: [sha] (SHA-256 of the picked file's bytes, as 64 hex characters)
/// names the file in the [PictureStore], and [file] is its name as an attached file (`<sha>.<ext>`). The box
/// (x, y, width, height, in page units, turned by [angle] radians about its top left corner) shows the part of the
/// file picked out by the crop ([cropX], [cropY], [cropW], [cropH]: fractions of the file's width and height, 0 to 1).
/// Cropping hides the rest and loses nothing. Never changes once made; edits make a copy.
public struct Picture: Equatable, Hashable {
    public var id: String
    public var x: Float
    public var y: Float
    public var width: Float
    public var height: Float
    public var file: String
    public var sha: String
    public var srcWidth: Int
    public var srcHeight: Int
    public var angle: Float
    public var cropX: Float
    public var cropY: Float
    public var cropW: Float
    public var cropH: Float

    public init(
        _ id: String, _ x: Float, _ y: Float, _ width: Float, _ height: Float, _ file: String, _ sha: String, _ srcWidth: Int, _ srcHeight: Int,
        angle: Float = 0, cropX: Float = 0, cropY: Float = 0, cropW: Float = 1, cropH: Float = 1
    ) {
        self.id = id; self.x = x; self.y = y; self.width = width; self.height = height; self.file = file; self.sha = sha
        self.srcWidth = srcWidth; self.srcHeight = srcHeight; self.angle = angle
        self.cropX = cropX; self.cropY = cropY; self.cropW = cropW; self.cropH = cropH
    }

    public func copy(
        id: String? = nil, x: Float? = nil, y: Float? = nil, width: Float? = nil, height: Float? = nil, file: String? = nil, sha: String? = nil,
        srcWidth: Int? = nil, srcHeight: Int? = nil, angle: Float? = nil, cropX: Float? = nil, cropY: Float? = nil, cropW: Float? = nil, cropH: Float? = nil
    ) -> Picture {
        Picture(id ?? self.id, x ?? self.x, y ?? self.y, width ?? self.width, height ?? self.height, file ?? self.file, sha ?? self.sha,
                srcWidth ?? self.srcWidth, srcHeight ?? self.srcHeight, angle: angle ?? self.angle,
                cropX: cropX ?? self.cropX, cropY: cropY ?? self.cropY, cropW: cropW ?? self.cropW, cropH: cropH ?? self.cropH)
    }

    /// The page point of the point (lx, ly) in the box's own frame: origin at (x, y), turned by [angle] about it.
    public func toPage(_ lx: Float, _ ly: Float) -> (Float, Float) {
        let c = cos(angle); let s = sin(angle)
        return (x + lx * c - ly * s, y + lx * s + ly * c)
    }

    /// The other way: where a page point is in the box's own frame.
    public func toLocal(_ px: Float, _ py: Float) -> (Float, Float) {
        let c = cos(angle); let s = sin(angle)
        let dx = px - x; let dy = py - y
        return (dx * c + dy * s, -dx * s + dy * c)
    }

    public func contains(_ px: Float, _ py: Float) -> Bool {
        let (lx, ly) = toLocal(px, py)
        return lx >= 0 && lx <= width && ly >= 0 && ly <= height
    }

    /// The four corners on the page, clockwise from the top left.
    public func corners() -> [(Float, Float)] { [toPage(0, 0), toPage(width, 0), toPage(width, height), toPage(0, height)] }

    /// The picture after a move, resize or turn by [map] (a move, a uniform scale and a turn, as the lasso makes).
    public func moved(_ map: Affine) -> Picture {
        let scale = Float(abs(map.a * map.d - map.b * map.c).squareRoot())
        let turn = Float(atan2(map.b, map.a))
        return copy(x: map.x(x, y), y: map.y(x, y), width: width * scale, height: height * scale, angle: angle + turn)
    }

    /// Page units for one pixel of the file at this size (the same both ways, as a crop never stretches).
    public var unitsPerPixel: Float { width / (cropW * Float(srcWidth)) }

    /// The picture showing the part ([cx], [cy], [cw], [ch]) of the file instead, at the same size per pixel and with
    /// what stays visible exactly where it was (so dragging an edge in moves only that edge, and widening the crop
    /// gives back what was hidden). The part is kept inside the file and at least [MIN_CROP] across.
    public func cropped(_ cx: Float, _ cy: Float, _ cw: Float, _ ch: Float) -> Picture {
        let w = cw.coerceIn(Picture.MIN_CROP, 1)
        let h = ch.coerceIn(Picture.MIN_CROP, 1)
        let nx = cx.coerceIn(0, 1 - w)
        let ny = cy.coerceIn(0, 1 - h)
        let s = unitsPerPixel
        // How far the new top left is from the old one, in the box's own frame.
        let lx = (nx - cropX) * Float(srcWidth) * s
        let ly = (ny - cropY) * Float(srcHeight) * s
        let (px, py) = toPage(lx, ly)
        return copy(x: px, y: py, width: w * Float(srcWidth) * s, height: h * Float(srcHeight) * s, cropX: nx, cropY: ny, cropW: w, cropH: h)
    }

    /// The picture with the crop handle [handle] dragged to the page point ([px], [py]): 0 to 3 are the corners from the
    /// top left clockwise, 4 to 7 the top, right, bottom and left middles. The part is kept inside the file and at
    /// least [MIN_CROP] across; the opposite edges do not move.
    public func cropDragged(_ handle: Int, _ px: Float, _ py: Float) -> Picture {
        let (lx, ly) = toLocal(px, py)
        let s = unitsPerPixel
        let fx = cropX + lx / (Float(srcWidth) * s) // where in the file the pen is
        let fy = cropY + ly / (Float(srcHeight) * s)
        var l = cropX; var r = cropX + cropW; var t = cropY; var b = cropY + cropH
        if handle == 0 || handle == 3 || handle == 7 { l = fx.coerceIn(0, r - Picture.MIN_CROP) }
        if handle == 1 || handle == 2 || handle == 5 { r = fx.coerceIn(l + Picture.MIN_CROP, 1) }
        if handle == 0 || handle == 1 || handle == 4 { t = fy.coerceIn(0, b - Picture.MIN_CROP) }
        if handle == 2 || handle == 3 || handle == 6 { b = fy.coerceIn(t + Picture.MIN_CROP, 1) }
        return cropped(l, t, r - l, b - t)
    }

    /// Shows the whole file again, with what was visible kept where it was.
    public func uncropped() -> Picture { cropped(0, 0, 1, 1) }

    public var isCropped: Bool { cropX != 0 || cropY != 0 || cropW != 1 || cropH != 1 }

    /// The smallest part of the file a crop may leave, as a fraction of its width or height.
    public static let MIN_CROP: Float = 0.02

    /// A new picture of a [srcWidth] by [srcHeight] file, centred on a page of [pageW] by [pageH]: [fraction] of the
    /// page's width across, but no taller than [fraction] of the page's height.
    public static func placed(_ id: String, _ file: String, _ sha: String, _ srcWidth: Int, _ srcHeight: Int, _ pageW: Float, _ pageH: Float, fraction: Float = 0.6) -> Picture {
        precondition(srcWidth > 0 && srcHeight > 0, "an empty picture")
        let w = min(pageW * fraction, pageH * fraction * Float(srcWidth) / Float(srcHeight))
        let h = w * Float(srcHeight) / Float(srcWidth)
        return Picture(id, (pageW - w) / 2, (pageH - h) / 2, w, h, file, sha, srcWidth, srcHeight)
    }
}

/// The picked files' bytes, by hash, for as long as the app runs (saving them with the notebook comes with saving to disk).
public final class PictureStore {
    private var bytes: [String: Data] = [:]

    public init() {}

    /// Keeps [data] and returns its SHA-256 as 64 hex characters; the same bytes twice are kept once.
    public func put(_ data: Data) -> String {
        let sha = PictureStore.sha256(data).map { String(format: "%02x", $0) }.joined()
        if bytes[sha] == nil { bytes[sha] = data }
        return sha
    }

    public func get(_ sha: String) -> Data? { bytes[sha] }

    public var size: Int { bytes.count }

    /// Files over this are refused (25 MB).
    public static let MAX_BYTES = 25 * 1024 * 1024

    private static let K: [UInt32] = [
        0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
        0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
        0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
        0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
        0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
        0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
        0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
        0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
    ]

    /// SHA-256 (FIPS 180-4). Java has MessageDigest; Swift on Linux has no CryptoKit and the package takes no other dependency, so it is written out here.
    static func sha256(_ data: Data) -> [UInt8] {
        var h: [UInt32] = [0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19]
        var msg = [UInt8](data)
        let bitLen = UInt64(msg.count) &* 8
        msg.append(0x80)
        while msg.count % 64 != 56 { msg.append(0) }
        for i in (0..<8).reversed() { msg.append(UInt8(truncatingIfNeeded: bitLen >> (UInt64(i) * 8))) }
        func rotr(_ x: UInt32, _ n: UInt32) -> UInt32 { (x >> n) | (x << (32 - n)) }
        var w = [UInt32](repeating: 0, count: 64)
        var chunk = 0
        while chunk < msg.count {
            for t in 0..<16 {
                let o = chunk + t * 4
                w[t] = UInt32(msg[o]) << 24 | UInt32(msg[o + 1]) << 16 | UInt32(msg[o + 2]) << 8 | UInt32(msg[o + 3])
            }
            for t in 16..<64 {
                let s0 = rotr(w[t - 15], 7) ^ rotr(w[t - 15], 18) ^ (w[t - 15] >> 3)
                let s1 = rotr(w[t - 2], 17) ^ rotr(w[t - 2], 19) ^ (w[t - 2] >> 10)
                w[t] = w[t - 16] &+ s0 &+ w[t - 7] &+ s1
            }
            var a = h[0], b = h[1], c = h[2], d = h[3], e = h[4], f = h[5], g = h[6], hh = h[7]
            for t in 0..<64 {
                let s1 = rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25)
                let ch = (e & f) ^ (~e & g)
                let t1 = hh &+ s1 &+ ch &+ K[t] &+ w[t]
                let s0 = rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22)
                let maj = (a & b) ^ (a & c) ^ (b & c)
                let t2 = s0 &+ maj
                hh = g; g = f; f = e; e = d &+ t1; d = c; c = b; b = a; a = t1 &+ t2
            }
            h[0] = h[0] &+ a; h[1] = h[1] &+ b; h[2] = h[2] &+ c; h[3] = h[3] &+ d
            h[4] = h[4] &+ e; h[5] = h[5] &+ f; h[6] = h[6] &+ g; h[7] = h[7] &+ hh
            chunk += 64
        }
        var out: [UInt8] = []
        for v in h { out += [UInt8(v >> 24), UInt8((v >> 16) & 0xff), UInt8((v >> 8) & 0xff), UInt8(v & 0xff)] }
        return out
    }
}
