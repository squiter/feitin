import Foundation
import Testing
@testable import FeitinCore

@Suite("AuthInputTests")
struct AuthInputTests {
    @Test("Accepts and normalizes addresses the server accepts", arguments: [
        ("  Ana.Silva+tag@Example.COM \n", "ana.silva+tag@example.com"),
        ("josé@exemplo.com.br", "josé@exemplo.com.br"),
        ("a@[203.0.113.1]", "a@[203.0.113.1]"),
    ])
    func acceptsValidEmail(raw: String, expected: String) {
        #expect(EmailAddress.normalize(raw) == expected)
    }

    @Test("Rejects addresses the server rejects", arguments: [
        "", "ana", "ana@localhost", "@example.com", "ana@", "a@b@c.com", "ana @example.com",
        "Ana <ana@example.com>", "\"ana\"@example.com", ".ana@example.com", "an..a@example.com",
        "ana@example.com.", "ana,b@example.com", String(repeating: "a", count: 250) + "@b.com",
    ])
    func rejectsInvalidEmail(raw: String) {
        #expect(EmailAddress.normalize(raw) == nil)
    }

    @Test("Extracts tokens from server links and passes bare codes through")
    func parsesAuthLinks() {
        let server = "https://tasks.example.com"
        #expect(AuthLink.invite.token(from: " \(server)/?invite=ab%2Bc ", serverURL: server) == "ab+c")
        #expect(AuthLink.invite.token(from: "\(server)/register?invite=xyz", serverURL: server) == "xyz")
        #expect(AuthLink.reset.token(from: "\(server)/?reset=r1", serverURL: server) == "r1")
        #expect(AuthLink.reset.token(from: " r1\n", serverURL: server) == "r1")
        #expect(AuthLink.reset.token(from: "\(server)/?invite=abc", serverURL: server) == nil)
        #expect(AuthLink.invite.token(from: "   ", serverURL: server) == nil)
    }

    @Test("Never surfaces raw server text and distinguishes failure kinds")
    func mapsErrorsToPortuguese() {
        let invalid = FeitinAPIError.httpError(statusCode: 400, message: "email must be a valid address")
        #expect(AuthErrorMessage.text(for: invalid) == AuthErrorMessage.invalidEmail)

        let failures: [any Error] = [
            invalid,
            FeitinAPIError.unauthorized,
            FeitinAPIError.httpError(statusCode: 429, message: "too many attempts, try again later"),
            URLError(.notConnectedToInternet),
        ]
        let messages = failures.map { AuthErrorMessage.text(for: $0) }
        #expect(Set(messages).count == failures.count)

        let unknown = FeitinAPIError.httpError(statusCode: 400, message: "some new english error")
        #expect(!AuthErrorMessage.text(for: unknown).contains("english"))
    }
}
