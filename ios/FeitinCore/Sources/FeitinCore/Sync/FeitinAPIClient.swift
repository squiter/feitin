import Foundation

public struct AuthStatus: Codable, Sendable, Equatable {
    public let needsBootstrap: Bool
    public let registrationMode: String

    enum CodingKeys: String, CodingKey {
        case needsBootstrap = "needs_bootstrap"
        case registrationMode = "registration_mode"
    }

    public init(needsBootstrap: Bool, registrationMode: String) {
        self.needsBootstrap = needsBootstrap
        self.registrationMode = registrationMode
    }
}

public struct APITokenInfo: Codable, Sendable, Equatable, Identifiable {
    public let id: String
    public let name: String
    public let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case name
        case createdAt = "created_at"
    }

    public init(id: String, name: String, createdAt: String) {
        self.id = id
        self.name = name
        self.createdAt = createdAt
    }
}

public struct CreatedAPIToken: Codable, Sendable, Equatable {
    public let token: APITokenInfo
    public let rawToken: String

    enum CodingKeys: String, CodingKey {
        case token
        case rawToken = "raw_token"
    }

    public init(token: APITokenInfo, rawToken: String) {
        self.token = token
        self.rawToken = rawToken
    }
}

public struct PushPreferences: Codable, Sendable, Equatable {
    public var dailyDigestEnabled: Bool
    public var dailyDigestTime: String

    enum CodingKeys: String, CodingKey {
        case dailyDigestEnabled = "daily_digest_enabled"
        case dailyDigestTime = "daily_digest_time"
    }

    public init(dailyDigestEnabled: Bool, dailyDigestTime: String) {
        self.dailyDigestEnabled = dailyDigestEnabled
        self.dailyDigestTime = dailyDigestTime
    }
}

public struct SyncMutationResult: Codable, Sendable, Equatable {
    public let mutationID: String
    public let status: String
    public let syncSeq: Int64
    public let error: String?

    enum CodingKeys: String, CodingKey {
        case mutationID = "mutation_id"
        case status
        case syncSeq = "sync_seq"
        case error
    }

    public init(mutationID: String, status: String, syncSeq: Int64, error: String? = nil) {
        self.mutationID = mutationID
        self.status = status
        self.syncSeq = syncSeq
        self.error = error
    }
}

public struct SyncPushResponse: Codable, Sendable, Equatable {
    public let cursor: Int64
    public let results: [SyncMutationResult]

    public init(cursor: Int64, results: [SyncMutationResult]) {
        self.cursor = cursor
        self.results = results
    }
}

public enum FeitinAPIError: Error, Sendable, Equatable {
    case invalidURL
    case unauthorized
    case httpError(statusCode: Int, message: String)
    case decodingError(String)
}

public protocol FeitinAPI: Sendable {
    func authStatus() async throws -> AuthStatus
    func login(email: String, password: String) async throws -> User
    func register(email: String, displayName: String, password: String, inviteToken: String?) async throws -> User
    func me() async throws -> User
    func createAPIToken(name: String) async throws -> CreatedAPIToken
    func syncPull(since cursor: Int64) async throws -> SyncPullResponse
    func syncPush(mutations: [SyncMutation]) async throws -> SyncPushResponse
    func getPushPreferences() async throws -> PushPreferences
    func updatePushPreferences(enabled: Bool, time: String) async throws -> PushPreferences
    func exportAccountJSON() async throws -> Data
}

private struct AuthUserResponse: Decodable {
    let user: User
}

private struct APIErrorWire: Decodable {
    let error: String?
    let message: String?
}

public final class URLSessionFeitinAPI: FeitinAPI, @unchecked Sendable {
    private let baseURL: URL
    private let session: URLSession
    private let lock = NSLock()
    private var bearerToken: String?

    public init(baseURL: URL, bearerToken: String? = nil, session: URLSession? = nil) {
        self.baseURL = baseURL
        self.bearerToken = bearerToken
        if let session {
            self.session = session
        } else {
            let config = URLSessionConfiguration.default
            config.httpCookieStorage = HTTPCookieStorage.shared
            config.httpShouldSetCookies = true
            self.session = URLSession(configuration: config)
        }
    }

    public func setBearerToken(_ token: String?) {
        lock.lock()
        defer { lock.unlock() }
        self.bearerToken = token
    }

    public func currentBearerToken() -> String? {
        lock.lock()
        defer { lock.unlock() }
        return self.bearerToken
    }

    public func authStatus() async throws -> AuthStatus {
        try await request(path: "/api/v1/auth/status", method: "GET")
    }

    public func login(email: String, password: String) async throws -> User {
        struct LoginBody: Encodable {
            let email: String
            let password: String
        }
        let response: AuthUserResponse = try await request(
            path: "/api/v1/auth/login",
            method: "POST",
            body: LoginBody(email: email, password: password)
        )
        return response.user
    }

    public func register(email: String, displayName: String, password: String, inviteToken: String?) async throws -> User {
        struct RegisterBody: Encodable {
            let email: String
            let displayName: String
            let password: String
            let inviteToken: String?

            enum CodingKeys: String, CodingKey {
                case email
                case displayName = "display_name"
                case password
                case inviteToken = "invite_token"
            }
        }
        let response: AuthUserResponse = try await request(
            path: "/api/v1/auth/register",
            method: "POST",
            body: RegisterBody(email: email, displayName: displayName, password: password, inviteToken: inviteToken)
        )
        return response.user
    }

    public func me() async throws -> User {
        let response: AuthUserResponse = try await request(path: "/api/v1/auth/me", method: "GET")
        return response.user
    }

    public func createAPIToken(name: String) async throws -> CreatedAPIToken {
        struct CreateTokenBody: Encodable {
            let name: String
        }
        return try await request(
            path: "/api/v1/auth/tokens",
            method: "POST",
            body: CreateTokenBody(name: name)
        )
    }

    public func syncPull(since cursor: Int64) async throws -> SyncPullResponse {
        try await request(path: "/api/v1/sync/pull?since=\(cursor)", method: "GET")
    }

    public func syncPush(mutations: [SyncMutation]) async throws -> SyncPushResponse {
        struct SyncPushBody: Encodable {
            let mutations: [SyncMutation]
        }
        return try await request(
            path: "/api/v1/sync/push",
            method: "POST",
            body: SyncPushBody(mutations: mutations)
        )
    }

    public func getPushPreferences() async throws -> PushPreferences {
        try await request(path: "/api/v1/push/preferences", method: "GET")
    }

    public func updatePushPreferences(enabled: Bool, time: String) async throws -> PushPreferences {
        try await request(
            path: "/api/v1/push/preferences",
            method: "PATCH",
            body: PushPreferences(dailyDigestEnabled: enabled, dailyDigestTime: time)
        )
    }

    public func exportAccountJSON() async throws -> Data {
        let (data, _) = try await performRaw(path: "/api/v1/account/export", method: "GET", bodyData: nil)
        return data
    }

    private func request<Response: Decodable>(
        path: String,
        method: String
    ) async throws -> Response {
        let (data, _) = try await performRaw(path: path, method: method, bodyData: nil)
        do {
            return try JSONDecoder().decode(Response.self, from: data)
        } catch {
            throw FeitinAPIError.decodingError(error.localizedDescription)
        }
    }

    private func request<Body: Encodable, Response: Decodable>(
        path: String,
        method: String,
        body: Body
    ) async throws -> Response {
        let bodyData = try JSONEncoder().encode(body)
        let (data, _) = try await performRaw(path: path, method: method, bodyData: bodyData)
        do {
            return try JSONDecoder().decode(Response.self, from: data)
        } catch {
            throw FeitinAPIError.decodingError(error.localizedDescription)
        }
    }

    private func performRaw(path: String, method: String, bodyData: Data?) async throws -> (Data, HTTPURLResponse) {
        guard let url = URL(string: path, relativeTo: baseURL) else {
            throw FeitinAPIError.invalidURL
        }
        var req = URLRequest(url: url)
        req.httpMethod = method
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        if let token = currentBearerToken(), !token.isEmpty {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        if let bodyData {
            req.httpBody = bodyData
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }

        let (data, response) = try await session.data(for: req)
        guard let httpResponse = response as? HTTPURLResponse else {
            throw FeitinAPIError.httpError(statusCode: -1, message: "Non-HTTP response")
        }
        if httpResponse.statusCode == 401 {
            throw FeitinAPIError.unauthorized
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            let parsed = try? JSONDecoder().decode(APIErrorWire.self, from: data)
            let message = parsed?.message ?? parsed?.error ?? HTTPURLResponse.localizedString(forStatusCode: httpResponse.statusCode)
            throw FeitinAPIError.httpError(statusCode: httpResponse.statusCode, message: message)
        }
        return (data, httpResponse)
    }
}
