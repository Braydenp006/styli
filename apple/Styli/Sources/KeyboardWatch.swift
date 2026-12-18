import Combine
import SwiftUI
import UIKit

/// How much of the screen the keyboard covers, in points (0 when it is down), so the floating pill can stay put while the
/// keyboard is up and only a card that is being typed into rises above it.
@MainActor
final class KeyboardWatch: ObservableObject {
    static let shared = KeyboardWatch()
    @Published private(set) var height: CGFloat = 0
    private var bag: Set<AnyCancellable> = []

    /// The home bar's room at the foot of the window, which a GeometryReader's inset stops telling apart from the
    /// keyboard while the keyboard is up.
    static var homeInset: CGFloat {
        let window = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.flatMap(\.windows).first { $0.isKeyWindow }
        return window?.safeAreaInsets.bottom ?? 0
    }

    private init() {
        let center = NotificationCenter.default
        center.publisher(for: UIResponder.keyboardWillChangeFrameNotification)
            .merge(with: center.publisher(for: UIResponder.keyboardWillHideNotification))
            .receive(on: RunLoop.main)
            .sink { [weak self] note in
                guard let self else { return }
                let end = (note.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect) ?? .zero
                let screen = UIScreen.main.bounds.height
                let h = note.name == UIResponder.keyboardWillHideNotification ? 0 : max(0, screen - end.minY)
                guard abs(h - self.height) > 0.5 else { return }
                let d = (note.userInfo?[UIResponder.keyboardAnimationDurationUserInfoKey] as? Double) ?? 0.25
                withAnimation(styMotion(.easeOut(duration: d))) { self.height = h } // in step with the keyboard itself
            }
            .store(in: &bag)
    }
}
