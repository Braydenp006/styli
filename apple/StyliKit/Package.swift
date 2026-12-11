// swift-tools-version:5.9
// StyliKit: the Android tablet app's logic (everything that is not a screen), ported from Kotlin.
// Plain Swift with no UIKit, so `swift test` runs on Linux as well as on a Mac. See docs/APPLE.md.
import PackageDescription

let package = Package(
    name: "StyliKit",
    platforms: [.iOS(.v17), .macOS(.v14)],
    products: [.library(name: "StyliKit", targets: ["StyliKit"])],
    dependencies: [
        .package(url: "https://github.com/apple/swift-protobuf.git", from: "1.28.0"),
    ],
    targets: [
        .target(name: "StyliKit", dependencies: [.product(name: "SwiftProtobuf", package: "swift-protobuf")]),
        .testTarget(name: "StyliKitTests", dependencies: ["StyliKit"]),
    ]
)
