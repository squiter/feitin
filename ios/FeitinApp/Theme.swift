import SwiftUI

enum FeitinTheme {
    // Lavanda Dark core palette
    static let darkBackground = Color(hex: "#14132b")
    static let darkSurface = Color(hex: "#1e1e3f")
    static let darkElevated = Color(hex: "#2d2b55")

    // Ametista Light palette
    static let lightBackground = Color(hex: "#f6f5fc")
    static let lightSurface = Color(hex: "#ffffff")
    static let lightElevated = Color(hex: "#ece9f9")

    // Shared brand accents
    static let gold = Color(hex: "#fad000")
    static let lavender = Color(hex: "#b362ff")
    static let coral = Color(hex: "#ff628c")
    static let mint = Color(hex: "#a5ff90")
    static let cyan = Color(hex: "#9effff")

    static func background(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? darkBackground : lightBackground
    }

    static func surface(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? darkSurface : lightSurface
    }

    static func elevated(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? darkElevated : lightElevated
    }

    static func priorityColor(_ priority: Int?) -> Color {
        switch priority ?? 4 {
        case 1: return coral
        case 2: return gold
        case 3: return cyan
        default: return lavender.opacity(0.65)
        }
    }
}

extension Color {
    init(hex: String) {
        let cleaned = hex.trimmingCharacters(in: CharacterSet.alphanumerics.inverted)
        var int: UInt64 = 0
        Scanner(string: cleaned).scanHexInt64(&int)
        let r, g, b, a: UInt64
        switch cleaned.count {
        case 6:
            (r, g, b, a) = (int >> 16 & 0xFF, int >> 8 & 0xFF, int & 0xFF, 255)
        case 8:
            (r, g, b, a) = (int >> 24 & 0xFF, int >> 16 & 0xFF, int >> 8 & 0xFF, int & 0xFF)
        default:
            (r, g, b, a) = (20, 19, 43, 255)
        }
        self.init(
            .sRGB,
            red: Double(r) / 255,
            green: Double(g) / 255,
            blue: Double(b) / 255,
            opacity: Double(a) / 255
        )
    }
}
