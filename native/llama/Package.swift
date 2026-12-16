// swift-tools-version:5.9
// The iPhone app's on-device AI: styli_llama.cpp (shared with the Android app, see android/llama) over llama.cpp's
// released framework. Swift Package Manager checks the download against the checksum before using it.
//   llama.cpp b13358    MIT (ggml and mtmd included, MIT)
import PackageDescription

let package = Package(
    name: "StyliLlama",
    platforms: [.iOS(.v17)],
    products: [.library(name: "StyliLlama", targets: ["StyliLlama"])],
    targets: [
        .binaryTarget(
            name: "llama",
            url: "https://github.com/ggml-org/llama.cpp/releases/download/b13358/llama-b13358-xcframework.zip",
            checksum: "ca2643e2a609d0d91f2424dbc3c530dd8b8efa7ec1c26d20390cad6b950797cb"),
        .target(name: "StyliLlama", dependencies: ["llama"], path: ".", exclude: ["Package.swift"],
                sources: ["styli_llama.cpp"], publicHeadersPath: "include"),
    ],
    cxxLanguageStandard: .cxx17
)
