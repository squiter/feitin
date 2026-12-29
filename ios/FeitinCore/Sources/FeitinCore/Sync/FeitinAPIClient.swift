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

public struct PasskeyBeginResponse: Sendable, Equatable {
    public let challengeID: String
    public let optionsJSON: Data

    public init(challengeID: String, optionsJSON: Data) {
        self.challengeID = challengeID
        self.optionsJSON = optionsJSON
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

public enum FeitinAPIError: Error, LocalizedError, Sendable, Equatable {
    case invalidURL
    case unauthorized
    case httpError(statusCode: Int, message: String)
    case decodingError(String)

    public var errorDescription: String? {
        switch self {
        case .invalidURL:
            return "URL do servidor inválida."
        case .unauthorized:
            return "E-mail ou senha inválidos (ou sessão expirada)."
        case let .httpError(code, message):
            return "Erro \(code): \(message)"
        case let .decodingError(detail):
            return "Resposta inesperada do servidor: \(detail)"
        }
    }
}

public protocol FeitinAPI: Sendable {
    func authStatus() async throws -> AuthStatus
    func login(email: String, password: String) async throws -> User
    func register(email: String, displayName: String, password: String, inviteToken: String?) async throws -> User
    func me() async throws -> User
    func listAPITokens() async throws -> [APITokenInfo]
    func createAPIToken(name: String) async throws -> CreatedAPIToken
    func revokeAPIToken(id: String) async throws
    func listPasskeys() async throws -> [PasskeyInfo]
    func deletePasskey(id: String) async throws
    func beginPasskeyLogin() async throws -> PasskeyBeginResponse
    func finishPasskeyLogin(challengeID: String, credentialJSON: Data) async throws -> User
    func createInvite(scope: String) async throws -> InviteResponse
    func listAdminUsers() async throws -> [User]
    func deleteAdminUser(id: String) async throws
    func createPasswordReset(userID: String) async throws -> PasswordResetResponse
    func listAdminBackups() async throws -> [BackupFileInfo]
    func createAdminBackup() async throws -> BackupFileInfo
    func getAdminVersion() async throws -> AdminVersionInfo
    func syncPull(since cursor: Int64) async throws -> SyncPullResponse
    func syncPush(mutations: [SyncMutation]) async throws -> SyncPushResponse
    func getPushPreferences() async throws -> PushPreferences
    func updatePushPreferences(enabled: Bool, time: String) async throws -> PushPreferences
    func exportAccountJSON() async throws -> Data
    func importAccountJSON(data: Data) async throws -> AccountImportSummary
    func clearAccountData() async throws -> AccountClearSummary
    func listTaskReminders(taskID: String) async throws -> [TaskReminderInfo]
    func createTaskReminder(taskID: String, remindAt: String) async throws -> TaskReminderInfo
    func deleteReminder(id: String) async throws
    func listProjectShares(projectID: String) async throws -> ProjectSharesResponse
    func shareProject(projectID: String, email: String) async throws -> ShareProjectResult
    func removeProjectMember(projectID: String, userID: String) async throws
    func revokeProjectShareInvite(projectID: String, inviteID: String) async throws
    func listPendingProjectInvites() async throws -> [PendingProjectInvite]
    func acceptProjectShareInvite(inviteID: String) async throws -> String
    func declineProjectShareInvite(inviteID: String) async throws
}

private struct AuthUserResponse: Decodable {
    let user: User
    let sessionToken: String?

    enum CodingKeys: String, CodingKey {
        case user
        case sessionToken = "session_token"
    }
}

private struct APIErrorWire: Decodable {
    let error: String?
    let message: String?
}

public typealias FeitinAPIClient = URLSessionFeitinAPI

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
        if let sessionToken = response.sessionToken, !sessionToken.isEmpty {
            setBearerToken(sessionToken)
        }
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
        if let sessionToken = response.sessionToken, !sessionToken.isEmpty {
            setBearerToken(sessionToken)
        }
        return response.user
    }

    public func resetPassword(token: String, password: String) async throws -> User {
        struct ResetBody: Encodable {
            let token: String
            let password: String
        }
        let response: AuthUserResponse = try await request(
            path: "/api/v1/auth/reset-password",
            method: "POST",
            body: ResetBody(token: token, password: password)
        )
        if let sessionToken = response.sessionToken, !sessionToken.isEmpty {
            setBearerToken(sessionToken)
        }
        return response.user
    }

    public func requestInvite(email: String, displayName: String, note: String) async throws {
        let body = try JSONEncoder().encode(["email": email, "display_name": displayName, "note": note])
        _ = try await performRaw(path: "/api/v1/auth/invite-requests", method: "POST", bodyData: body)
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

    public func listAPITokens() async throws -> [APITokenInfo] {
        struct TokensResponse: Decodable {
            let tokens: [APITokenInfo]
        }
        let response: TokensResponse = try await request(path: "/api/v1/auth/tokens", method: "GET")
        return response.tokens
    }

    public func revokeAPIToken(id: String) async throws {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        _ = try await performRaw(path: "/api/v1/auth/tokens/\(encodedID)", method: "DELETE", bodyData: nil)
    }

    public func listPasskeys() async throws -> [PasskeyInfo] {
        struct PasskeysResponse: Decodable {
            let passkeys: [PasskeyInfo]
        }
        let response: PasskeysResponse = try await request(path: "/api/v1/auth/passkeys", method: "GET")
        return response.passkeys
    }

    public func deletePasskey(id: String) async throws {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        _ = try await performRaw(path: "/api/v1/auth/passkeys/\(encodedID)", method: "DELETE", bodyData: nil)
    }

    public func beginPasskeyLogin() async throws -> PasskeyBeginResponse {
        let (data, _) = try await performRaw(path: "/api/v1/auth/passkeys/login/begin", method: "POST", bodyData: nil)
        guard let json = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              let challengeID = json["challenge_id"] as? String,
              let options = json["options"] else {
            throw FeitinAPIError.decodingError("Invalid passkey begin response")
        }
        let optionsData = try JSONSerialization.data(withJSONObject: options)
        return PasskeyBeginResponse(challengeID: challengeID, optionsJSON: optionsData)
    }

    public func finishPasskeyLogin(challengeID: String, credentialJSON: Data) async throws -> User {
        let credentialObj = try JSONSerialization.jsonObject(with: credentialJSON)
        let payload: [String: Any] = [
            "challenge_id": challengeID,
            "credential": credentialObj
        ]
        let bodyData = try JSONSerialization.data(withJSONObject: payload)
        let (data, _) = try await performRaw(path: "/api/v1/auth/passkeys/login/finish", method: "POST", bodyData: bodyData)
        do {
            return try JSONDecoder().decode(AuthUserResponse.self, from: data).user
        } catch {
            throw FeitinAPIError.decodingError(error.localizedDescription)
        }
    }

    public func createInvite(scope: String) async throws -> InviteResponse {
        struct InviteBody: Encodable {
            let scope: String
        }
        return try await request(
            path: "/api/v1/auth/invites",
            method: "POST",
            body: InviteBody(scope: scope)
        )
    }

    public func listAdminUsers() async throws -> [User] {
        struct UsersResponse: Decodable {
            let users: [User]
        }
        let response: UsersResponse = try await request(path: "/api/v1/admin/users", method: "GET")
        return response.users
    }

    public func deleteAdminUser(id: String) async throws {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        _ = try await performRaw(path: "/api/v1/admin/users/\(encodedID)", method: "DELETE", bodyData: nil)
    }

    public func createPasswordReset(userID: String) async throws -> PasswordResetResponse {
        let encodedID = userID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? userID
        return try await request(
            path: "/api/v1/admin/users/\(encodedID)/reset-password",
            method: "POST"
        )
    }

    public func listAdminBackups() async throws -> [BackupFileInfo] {
        struct BackupsResponse: Decodable {
            // Go encodes an empty snapshot directory as `null`.
            let backups: [BackupFileInfo]?
        }
        let response: BackupsResponse = try await request(path: "/api/v1/admin/backups", method: "GET")
        return response.backups ?? []
    }

    public func createAdminBackup() async throws -> BackupFileInfo {
        struct BackupResponse: Decodable {
            let backup: BackupFileInfo
        }
        let response: BackupResponse = try await request(path: "/api/v1/admin/backups", method: "POST")
        return response.backup
    }

    public func getAdminVersion() async throws -> AdminVersionInfo {
        try await request(path: "/api/v1/admin/version", method: "GET")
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
            body: SyncPushBody(mutations: mutations.map(\.wireValue))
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

    public func importAccountJSON(data: Data) async throws -> AccountImportSummary {
        let (response, _) = try await performRaw(path: "/api/v1/account/import", method: "POST", bodyData: data)
        do {
            return try JSONDecoder().decode(AccountImportSummary.self, from: response)
        } catch {
            throw FeitinAPIError.decodingError(error.localizedDescription)
        }
    }

    public func clearAccountData() async throws -> AccountClearSummary {
        try await request(path: "/api/v1/account/clear-data", method: "POST")
    }

    public func listTaskReminders(taskID: String) async throws -> [TaskReminderInfo] {
        struct Response: Decodable {
            let reminders: [TaskReminderInfo]
        }
        let encoded = taskID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? taskID
        let res: Response = try await request(path: "/api/v1/tasks/\(encoded)/reminders", method: "GET")
        return res.reminders
    }

    public func createTaskReminder(taskID: String, remindAt: String) async throws -> TaskReminderInfo {
        struct Body: Encodable {
            let remindAt: String
            enum CodingKeys: String, CodingKey {
                case remindAt = "remind_at"
            }
        }
        struct Response: Decodable {
            let reminder: TaskReminderInfo
        }
        let encoded = taskID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? taskID
        let res: Response = try await request(
            path: "/api/v1/tasks/\(encoded)/reminders",
            method: "POST",
            body: Body(remindAt: remindAt)
        )
        return res.reminder
    }

    public func deleteReminder(id: String) async throws {
        let encoded = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        _ = try await performRaw(path: "/api/v1/reminders/\(encoded)", method: "DELETE", bodyData: nil)
    }

    public func listProjectShares(projectID: String) async throws -> ProjectSharesResponse {
        try await request(path: "/api/v1/projects/\(projectID)/shares", method: "GET")
    }

    public func shareProject(projectID: String, email: String) async throws -> ShareProjectResult {
        struct ShareBody: Encodable {
            let email: String
        }
        return try await request(
            path: "/api/v1/projects/\(projectID)/shares",
            method: "POST",
            body: ShareBody(email: email)
        )
    }

    public func removeProjectMember(projectID: String, userID: String) async throws {
        _ = try await performRaw(path: "/api/v1/projects/\(projectID)/shares/\(userID)", method: "DELETE", bodyData: nil)
    }

    public func revokeProjectShareInvite(projectID: String, inviteID: String) async throws {
        _ = try await performRaw(path: "/api/v1/projects/\(projectID)/share-invites/\(inviteID)", method: "DELETE", bodyData: nil)
    }

    public func listPendingProjectInvites() async throws -> [PendingProjectInvite] {
        let res: PendingProjectInvitesResponse = try await request(path: "/api/v1/project-invites", method: "GET")
        return res.invites
    }

    public func acceptProjectShareInvite(inviteID: String) async throws -> String {
        struct EmptyBody: Encodable {}
        let res: AcceptProjectInviteResponse = try await request(
            path: "/api/v1/project-invites/\(inviteID)/accept",
            method: "POST",
            body: EmptyBody()
        )
        return res.projectID
    }

    public func declineProjectShareInvite(inviteID: String) async throws {
        _ = try await performRaw(path: "/api/v1/project-invites/\(inviteID)/decline", method: "POST", bodyData: nil)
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
        } else {
            req.setValue("bearer", forHTTPHeaderField: "X-Feitin-Session-Mode")
            if let scheme = baseURL.scheme, let host = baseURL.host {
                let portPart = baseURL.port.map { ":\($0)" } ?? ""
                req.setValue("\(scheme)://\(host)\(portPart)", forHTTPHeaderField: "Origin")
            }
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
