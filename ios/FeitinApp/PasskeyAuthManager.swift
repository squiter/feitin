import AuthenticationServices
import Foundation
import UIKit

enum PasskeyAuthError: LocalizedError {
    case invalidChallenge
    case missingCredential
    case invalidResponseEncoding
    case cancelled

    var errorDescription: String? {
        switch self {
        case .invalidChallenge:
            return "Invalid passkey challenge received from server."
        case .missingCredential:
            return "No passkey credential was returned."
        case .invalidResponseEncoding:
            return "Failed to encode passkey assertion."
        case .cancelled:
            return "Passkey sign-in was cancelled."
        }
    }
}

struct PasskeyAssertionPayload: Codable, Sendable {
    struct ResponsePayload: Codable, Sendable {
        let authenticatorData: String
        let clientDataJSON: String
        let signature: String
        let userHandle: String?
    }

    let id: String
    let rawId: String
    let type: String
    let response: ResponsePayload
}

struct PasskeyRegistrationPayload: Codable, Sendable {
    struct ResponsePayload: Codable, Sendable {
        let attestationObject: String
        let clientDataJSON: String
    }

    let id: String
    let rawId: String
    let type: String
    let response: ResponsePayload
}

@MainActor
final class PasskeyAuthManager: NSObject, ASAuthorizationControllerDelegate, ASAuthorizationControllerPresentationContextProviding {
    private var continuation: CheckedContinuation<Data, Error>?

    func signInWithPasskey(
        challengeID: String,
        challengeBase64URL: String,
        rpID: String
    ) async throws -> Data {
        _ = challengeID
        guard let challengeData = Data(base64URLEncoded: challengeBase64URL) else {
            throw PasskeyAuthError.invalidChallenge
        }

        let provider = ASAuthorizationPlatformPublicKeyCredentialProvider(relyingPartyIdentifier: rpID)
        let request = provider.createCredentialAssertionRequest(challenge: challengeData)
        let controller = ASAuthorizationController(authorizationRequests: [request])
        controller.delegate = self
        controller.presentationContextProvider = self

        return try await withCheckedThrowingContinuation { continuation in
            self.continuation = continuation
            controller.performRequests()
        }
    }

    func registerPasskey(
        challengeBase64URL: String,
        rpID: String,
        userName: String,
        userIDBase64URL: String
    ) async throws -> Data {
        guard let challengeData = Data(base64URLEncoded: challengeBase64URL),
              let userIDData = Data(base64URLEncoded: userIDBase64URL) else {
            throw PasskeyAuthError.invalidChallenge
        }

        let provider = ASAuthorizationPlatformPublicKeyCredentialProvider(relyingPartyIdentifier: rpID)
        let request = provider.createCredentialRegistrationRequest(
            challenge: challengeData,
            name: userName,
            userID: userIDData
        )
        let controller = ASAuthorizationController(authorizationRequests: [request])
        controller.delegate = self
        controller.presentationContextProvider = self

        return try await withCheckedThrowingContinuation { continuation in
            self.continuation = continuation
            controller.performRequests()
        }
    }

    func presentationAnchor(for controller: ASAuthorizationController) -> ASPresentationAnchor {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        if let keyWindow = scenes.flatMap(\.windows).first(where: \.isKeyWindow) {
            return keyWindow
        }
        if let firstWindow = scenes.flatMap(\.windows).first {
            return firstWindow
        }
        return ASPresentationAnchor()
    }

    func authorizationController(
        controller: ASAuthorizationController,
        didCompleteWithAuthorization authorization: ASAuthorization
    ) {
        if let credential = authorization.credential as? ASAuthorizationPlatformPublicKeyCredentialAssertion {
            let credentialID = credential.credentialID.base64URLEncodedString()
            let payload = PasskeyAssertionPayload(
                id: credentialID,
                rawId: credentialID,
                type: "public-key",
                response: PasskeyAssertionPayload.ResponsePayload(
                    authenticatorData: credential.rawAuthenticatorData.base64URLEncodedString(),
                    clientDataJSON: credential.rawClientDataJSON.base64URLEncodedString(),
                    signature: credential.signature.base64URLEncodedString(),
                    userHandle: credential.userID?.base64URLEncodedString()
                )
            )
            do {
                let encoded = try JSONEncoder().encode(payload)
                finish(with: .success(encoded))
            } catch {
                finish(with: .failure(PasskeyAuthError.invalidResponseEncoding))
            }
            return
        }

        if let credential = authorization.credential as? ASAuthorizationPlatformPublicKeyCredentialRegistration,
           let attestationObject = credential.rawAttestationObject {
            let credentialID = credential.credentialID.base64URLEncodedString()
            let payload = PasskeyRegistrationPayload(
                id: credentialID,
                rawId: credentialID,
                type: "public-key",
                response: PasskeyRegistrationPayload.ResponsePayload(
                    attestationObject: attestationObject.base64URLEncodedString(),
                    clientDataJSON: credential.rawClientDataJSON.base64URLEncodedString()
                )
            )
            do {
                let encoded = try JSONEncoder().encode(payload)
                finish(with: .success(encoded))
            } catch {
                finish(with: .failure(PasskeyAuthError.invalidResponseEncoding))
            }
            return
        }

        finish(with: .failure(PasskeyAuthError.missingCredential))
    }

    func authorizationController(
        controller: ASAuthorizationController,
        didCompleteWithError error: Error
    ) {
        if let authError = error as? ASAuthorizationError, authError.code == .canceled {
            finish(with: .failure(PasskeyAuthError.cancelled))
            return
        }
        finish(with: .failure(error))
    }

    private func finish(with result: Result<Data, Error>) {
        guard let continuation else { return }
        self.continuation = nil
        continuation.resume(with: result)
    }
}

private extension Data {
    init?(base64URLEncoded string: String) {
        var base64 = string
            .replacingOccurrences(of: "-", with: "+")
            .replacingOccurrences(of: "_", with: "/")
        let remainder = base64.count % 4
        if remainder > 0 {
            base64.append(String(repeating: "=", count: 4 - remainder))
        }
        self.init(base64Encoded: base64)
    }

    func base64URLEncodedString() -> String {
        base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }
}
