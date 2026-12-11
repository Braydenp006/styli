import SwiftUI

import StyliKit

// Depth, its levels and its token values are StyliKit's (Depth.swift there). This file draws them in SwiftUI.

private func argb(_ v: UInt32) -> Color {
    Color(.sRGB, red: Double((v >> 16) & 0xFF) / 255, green: Double((v >> 8) & 0xFF) / 255, blue: Double(v & 0xFF) / 255, opacity: Double((v >> 24) & 0xFF) / 255)
}

private struct DepthModifier<S: SwiftUI.Shape>: ViewModifier {
    let depth: Depth
    let shape: S
    @Environment(\.colorScheme) private var scheme

    func body(content: Content) -> some View {
        let s = StyDepth.spec(depth, dark: scheme == .dark)
        // Each layer, as on Android: the shape moved down and blurred, in the layer's colour, drawn under the element (whose
        // own background covers its middle). CSS blurs with a Gaussian of sigma = blur / 2, taken here as SwiftUI's blur radius.
        return content
            .background {
                ZStack {
                    ForEach(s.layers.indices, id: \.self) { i in
                        let l = s.layers[i]
                        shape.fill(argb(l.argb)).offset(y: CGFloat(l.dy)).blur(radius: CGFloat(l.blur) / 2)
                    }
                }
            }
            .overlay {
                // The dark-mode line: the part of the shape not covered by the same shape moved down 1 pt.
                if let line = s.topLine {
                    shape.subtracting(shape.offset(x: 0, y: 1)).fill(argb(line)).allowsHitTesting(false)
                }
            }
    }
}

extension View {
    /// Draws a level of depth around this element, which is `shape`. The shadow spills outside: whatever holds it must not clip it.
    func styDepth<S: SwiftUI.Shape>(_ depth: Depth, in shape: S) -> some View { modifier(DepthModifier(depth: depth, shape: shape)) }
}
