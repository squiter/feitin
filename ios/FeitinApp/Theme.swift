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
    static let softLavender = Color(hex: "#a599e9")
    static let coral = Color(hex: "#ff628c")
    static let orange = Color(hex: "#ff9d00")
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

    static func appGradient(_ scheme: ColorScheme) -> LinearGradient {
        if scheme == .dark {
            return LinearGradient(
                colors: [Color(hex: "#14132B"), Color(hex: "#1E1E3F"), Color(hex: "#2D2B55")],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
        } else {
            return LinearGradient(
                colors: [Color(hex: "#F5F2FF"), Color(hex: "#EAE3FF")],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
        }
    }

    static func cardSurface(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: "#232149") : Color(hex: "#FFFFFF")
    }

    static func border(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: "#B362FF").opacity(0.18) : Color(hex: "#6943FF").opacity(0.15)
    }

    static func cyanText(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: "#9EFFFF") : Color(hex: "#0E7490")
    }

    static func mintText(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: "#A5FF90") : Color(hex: "#15803D")
    }

    static func goldText(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: "#FAD000") : Color(hex: "#B45309")
    }

    static func lavenderText(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: "#B362FF") : Color(hex: "#6D28D9")
    }

    static func coralText(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: "#FF628C") : Color(hex: "#BE123C")
    }

    static func orangeText(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: "#FF9D00") : Color(hex: "#C2410C")
    }

    static func priorityColor(_ priority: Int?, scheme: ColorScheme) -> Color {
        switch priority ?? 4 {
        case 1: return coralText(scheme)
        case 2: return goldText(scheme)
        case 3: return cyanText(scheme)
        default: return lavenderText(scheme).opacity(0.65)
        }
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

private struct FeitinWaveShape: Shape {
    let startY: CGFloat
    let c1X: CGFloat
    let c1Y: CGFloat
    let midX: CGFloat
    let midY: CGFloat
    let endY: CGFloat

    func path(in rect: CGRect) -> Path {
        let sx = rect.width / 800
        let sy = rect.height / 840
        // Mirror c1 across mid to match SVG's smooth quadratic `T` command.
        let c2X = 2 * midX - c1X
        let c2Y = 2 * midY - c1Y

        var path = Path()
        path.move(to: CGPoint(x: 0, y: startY * sy))
        path.addQuadCurve(
            to: CGPoint(x: midX * sx, y: midY * sy),
            control: CGPoint(x: c1X * sx, y: c1Y * sy)
        )
        path.addQuadCurve(
            to: CGPoint(x: rect.width, y: endY * sy),
            control: CGPoint(x: c2X * sx, y: c2Y * sy)
        )
        path.addLine(to: CGPoint(x: rect.width, y: rect.height))
        path.addLine(to: CGPoint(x: 0, y: rect.height))
        path.closeSubpath()
        return path
    }
}

struct FeitinWaveBackdrop: View {
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        ZStack {
            FeitinTheme.appGradient(colorScheme)

            FeitinWaveShape(
                startY: 610, c1X: 180, c1Y: 510, midX: 380, midY: 570, endY: 520
            )
            .fill(colorScheme == .dark ? Color(hex: "#171535") : Color(hex: "#DDD5FA"))

            FeitinWaveShape(
                startY: 680, c1X: 240, c1Y: 600, midX: 480, midY: 660, endY: 630
            )
            .fill(colorScheme == .dark ? Color(hex: "#13112D") : Color(hex: "#CEC2F5"))
        }
        .ignoresSafeArea()
        .allowsHitTesting(false)
    }
}

private struct FeitinScreenBackgroundModifier: ViewModifier {
    func body(content: Content) -> some View {
        content
            .scrollContentBackground(.hidden)
            .background(FeitinWaveBackdrop())
    }
}

extension View {
    func feitinScreenBackground() -> some View {
        modifier(FeitinScreenBackgroundModifier())
    }
}
