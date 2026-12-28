import Foundation

public enum EmailAddress {
    /// Mirrors `NormalizeEmail` in backend/internal/logic/auth.go: the trimmed, lowercased
    /// address, or nil when the server would reject it.
    public static func normalize(_ raw: String) -> String? {
        let email = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard email.utf8.count <= 254 else { return nil }
        let parts = email.split(separator: "@", omittingEmptySubsequences: false)
        guard parts.count == 2, isDotAtom(parts[0]), parts[1].contains(".") else { return nil }
        guard isDotAtom(parts[1]) || isIPLiteral(parts[1]) else { return nil }
        return email
    }

    /// Go's `net/mail` dot-atom: non-empty atoms of printable ASCII (minus specials) or non-ASCII.
    private static func isDotAtom(_ text: Substring) -> Bool {
        text.split(separator: ".", omittingEmptySubsequences: false).allSatisfy { atom in
            !atom.isEmpty && atom.unicodeScalars.allSatisfy { scalar in
                scalar.value >= 0x80 || (0x21...0x7E ~= scalar.value && !"()<>[]:;@\\,\"".unicodeScalars.contains(scalar))
            }
        }
    }

    private static func isIPLiteral(_ text: Substring) -> Bool {
        guard text.hasPrefix("["), text.hasSuffix("]") else { return false }
        let address = String(text.dropFirst().dropLast())
        var v4 = in_addr()
        var v6 = in6_addr()
        return inet_pton(AF_INET, address, &v4) == 1 || inet_pton(AF_INET6, address, &v6) == 1
    }
}

/// An invite or password-reset credential pasted as either a link or a bare code.
public enum AuthLink: String, Sendable {
    case invite
    case reset

    /// Returns the token to send, or nil when the input is empty or a server link without one.
    public func token(from raw: String, serverURL: String) -> String? {
        let text = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        // Project-share invites are issued by the backend as `/register?invite=`.
        let isServerLink = text.hasPrefix("\(serverURL)/?")
            || (self == .invite && text.hasPrefix("\(serverURL)/register?"))
        let token = isServerLink
            ? URLComponents(string: text)?.queryItems?.first { $0.name == rawValue }?.value
            : text
        guard let token, !token.isEmpty else { return nil }
        return token
    }
}

/// User-facing Portuguese text for failures on the signed-out screens.
public enum AuthErrorMessage {
    public static let invalidEmail = "Informe um e-mail válido, como voce@exemplo.com."

    public static func text(for error: any Error) -> String {
        switch error {
        case let api as FeitinAPIError:
            switch api {
            case .invalidURL:
                return "URL do servidor inválida."
            case .unauthorized:
                return "E-mail ou senha incorretos."
            case let .httpError(status, message):
                return text(status: status, message: message)
            case .decodingError:
                return "O servidor enviou uma resposta inesperada."
            }
        case let url as URLError:
            switch url.code {
            case .badURL, .unsupportedURL:
                return "URL do servidor inválida."
            case .badServerResponse:
                return "O servidor recusou o pedido. Tente novamente."
            default:
                return "Não foi possível conectar ao servidor. Confira sua conexão."
            }
        default:
            return "Não foi possível concluir. Tente novamente."
        }
    }

    private static func text(status: Int, message: String) -> String {
        switch message {
        case "email is required", "email is too long", "email must be a valid address",
             "email must include a valid domain":
            return invalidEmail
        case "password must be at least 10 characters":
            return "A senha precisa ter pelo menos 10 caracteres."
        case "password must be at most 128 characters":
            return "A senha pode ter no máximo 128 caracteres."
        case "display name is required":
            return "Informe seu nome."
        case "display name must be at most 80 characters":
            return "O nome pode ter no máximo 80 caracteres."
        case "an invite token is required", "invite has already been used", "invite has expired",
             "invite is invalid, expired, or already used":
            return "Convite inválido, expirado ou já usado. Peça um novo ao administrador."
        case "reset link is invalid, expired, or already used":
            return "Link de redefinição inválido, expirado ou já usado. Peça um novo ao administrador."
        case "registration is closed":
            return "O cadastro está fechado neste servidor."
        case "an account with this email already exists":
            return "Já existe uma conta com este e-mail."
        default:
            break
        }
        switch status {
        case 429:
            return "Muitas tentativas. Aguarde um pouco e tente novamente."
        case 400..<500:
            return "O servidor recusou o pedido. Confira os dados e tente novamente."
        default:
            return "O servidor encontrou um erro. Tente novamente em instantes."
        }
    }
}
