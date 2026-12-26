import Foundation
import Testing
@testable import FeitinCore

private actor MockFeitinAPI: FeitinAPI {
    var pullResponses: [Int64: SyncPullResponse] = [:]
    var pushResponse: SyncPushResponse = SyncPushResponse(cursor: 0, results: [])
    var pulledCursors: [Int64] = []
    var pushedBatches: [[SyncMutation]] = []

    func setPullResponse(forSince since: Int64, response: SyncPullResponse) {
        pullResponses[since] = response
    }

    func setPushResponse(_ response: SyncPushResponse) {
        pushResponse = response
    }

    func authStatus() async throws -> AuthStatus {
        AuthStatus(needsBootstrap: false, registrationMode: "invite_only")
    }

    func login(email: String, password: String) async throws -> User {
        User(id: "u1", email: email, displayName: "User", role: .admin, createdAt: "2026-01-01T00:00:00Z")
    }

    func register(email: String, displayName: String, password: String, inviteToken: String?) async throws -> User {
        User(id: "u1", email: email, displayName: displayName, role: .admin, createdAt: "2026-01-01T00:00:00Z")
    }

    func me() async throws -> User {
        User(id: "u1", email: "user@example.com", displayName: "User", role: .admin, createdAt: "2026-01-01T00:00:00Z")
    }

    func createAPIToken(name: String) async throws -> CreatedAPIToken {
        CreatedAPIToken(
            token: APITokenInfo(id: "tok1", name: name, createdAt: "2026-01-01T00:00:00Z"),
            rawToken: "ftn_test"
        )
    }

    func syncPull(since cursor: Int64) async throws -> SyncPullResponse {
        pulledCursors.append(cursor)
        return pullResponses[cursor] ?? SyncPullResponse(cursor: cursor, projects: [], sections: [], tasks: [])
    }

    func syncPush(mutations: [SyncMutation]) async throws -> SyncPushResponse {
        pushedBatches.append(mutations)
        return pushResponse
    }

    func getPushPreferences() async throws -> PushPreferences {
        PushPreferences(dailyDigestEnabled: false, dailyDigestTime: "08:00")
    }

    func updatePushPreferences(enabled: Bool, time: String) async throws -> PushPreferences {
        PushPreferences(dailyDigestEnabled: enabled, dailyDigestTime: time)
    }

    func exportAccountJSON() async throws -> Data {
        Data("{}".utf8)
    }

    func listAPITokens() async throws -> [APITokenInfo] { [] }
    func revokeAPIToken(id: String) async throws {}
    func listPasskeys() async throws -> [PasskeyInfo] { [] }
    func deletePasskey(id: String) async throws {}
    func beginPasskeyLogin() async throws -> PasskeyBeginResponse {
        PasskeyBeginResponse(challengeID: "c1", optionsJSON: Data("{}".utf8))
    }
    func finishPasskeyLogin(challengeID: String, credentialJSON: Data) async throws -> User {
        User(id: "u1", email: "user@example.com", displayName: "User", role: .admin, createdAt: "2026-01-01T00:00:00Z")
    }
    func createInvite(scope: String) async throws -> InviteResponse {
        InviteResponse(id: "inv1", token: "tok1", scope: scope, expiresAt: "2026-01-02T00:00:00Z")
    }
    func listAdminUsers() async throws -> [User] { [] }
    func deleteAdminUser(id: String) async throws {}
    func createPasswordReset(userID: String) async throws -> PasswordResetResponse {
        PasswordResetResponse(id: "rst1", token: "tok1", expiresAt: "2026-01-02T00:00:00Z")
    }
    func listAdminBackups() async throws -> [BackupFileInfo] { [] }
    func createAdminBackup() async throws -> BackupFileInfo {
        BackupFileInfo(filename: "feitin-backup.db", sizeBytes: 1024, createdAt: "2026-01-01T00:00:00Z")
    }
    func getAdminVersion() async throws -> AdminVersionInfo {
        AdminVersionInfo(current: "1.0.0", latest: "1.0.0", updateAvailable: false, releaseURL: "https://example.com")
    }
    func importAccountJSON(data: Data) async throws {}
    func clearAccountData() async throws {}
    func listTaskReminders(taskID: String) async throws -> [TaskReminderInfo] { [] }
    func createTaskReminder(taskID: String, remindAt: String) async throws -> TaskReminderInfo {
        TaskReminderInfo(id: "rem1", taskID: taskID, remindAt: remindAt)
    }
    func deleteReminder(id: String) async throws {}
    func listProjectShares(projectID: String) async throws -> ProjectSharesResponse {
        ProjectSharesResponse(
            owner: ProjectShareOwner(userID: "u1", email: "owner@example.com"),
            members: [],
            pendingInvites: []
        )
    }
    func shareProject(projectID: String, email: String) async throws -> ShareProjectResult {
        ShareProjectResult(kind: "project_invite")
    }
    func removeProjectMember(projectID: String, userID: String) async throws {}
    func revokeProjectShareInvite(projectID: String, inviteID: String) async throws {}
    func listPendingProjectInvites() async throws -> [PendingProjectInvite] { [] }
    func acceptProjectShareInvite(inviteID: String) async throws -> String { "" }
    func declineProjectShareInvite(inviteID: String) async throws {}
}

@Suite("SyncEngineTests")
struct SyncEngineTests {
    @Test func mergePullUpsertsTombstonesAndRevokedProjects() {
        let p1 = Project(
            id: "p1", ownerUserID: "u1", name: "Inbox", visibility: .personal,
            isInbox: true, color: "slate", sortOrder: 0,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
        let p2 = Project(
            id: "p2", ownerUserID: "u2", name: "Shared", visibility: .shared,
            isInbox: false, color: "blue", sortOrder: 1,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
        let s2 = Section(
            id: "s2", projectID: "p2", name: "Sec", sortOrder: 0,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
        let t1 = FeitinTask(
            id: "t1", projectID: "p1", createdByUserID: "u1", title: "Keep",
            sortOrder: 0, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
        let t2 = FeitinTask(
            id: "t2", projectID: "p2", createdByUserID: "u2", title: "Revoked",
            sortOrder: 1, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
        let initial = LocalState(userID: "u1", cursor: 1, projects: [p1, p2], sections: [s2], tasks: [t1, t2])

        let t1Deleted = FeitinTask(
            id: "t1", projectID: "p1", createdByUserID: "u1", title: "Keep",
            sortOrder: 0, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-02T00:00:00Z",
            deletedAt: "2026-01-02T00:00:00Z"
        )
        let t3 = FeitinTask(
            id: "t3", projectID: "p1", createdByUserID: "u1", title: "New",
            sortOrder: 2, createdAt: "2026-01-02T00:00:00Z", updatedAt: "2026-01-02T00:00:00Z"
        )

        let delta = SyncPullResponse(
            cursor: 5,
            projects: [],
            sections: [],
            tasks: [t1Deleted, t3],
            revokedProjectIDs: ["p2"]
        )

        let merged = mergePullIntoState(initial, delta: delta)
        #expect(merged.cursor == 5)
        #expect(merged.projects.map(\.id) == ["p1"])
        #expect(merged.sections.isEmpty)
        #expect(merged.tasks.map(\.id) == ["t3"])
    }

    @Test func offlineStoreCrossUserWipe() async throws {
        let tmpURL = FileManager.default.temporaryDirectory
            .appendingPathComponent("feitin_test_\(UUID().uuidString).json")
        defer { try? FileManager.default.removeItem(at: tmpURL) }

        let store = OfflineStore(fileURL: tmpURL)
        let t1 = FeitinTask(
            id: "t1", projectID: "p1", createdByUserID: "u1", title: "Private",
            sortOrder: 0, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
        try await store.save(LocalState(userID: "u1", cursor: 10, tasks: [t1]))

        let loadedSame = try await store.load(forUserID: "u1")
        #expect(loadedSame.tasks.count == 1)

        let loadedOther = try await store.load(forUserID: "u2")
        #expect(loadedOther.userID == "u2")
        #expect(loadedOther.cursor == 0)
        #expect(loadedOther.tasks.isEmpty)
    }

    @Test func syncEngineOutboxDrainAndCursorRegressionFullPull() async throws {
        let tmpURL = FileManager.default.temporaryDirectory
            .appendingPathComponent("feitin_sync_\(UUID().uuidString).json")
        defer { try? FileManager.default.removeItem(at: tmpURL) }

        let store = OfflineStore(fileURL: tmpURL)
        let api = MockFeitinAPI()
        let mutation = SyncMutation(mutationID: "m1", type: "task.create", entityID: "t1", projectID: "p1", title: "Buy milk")

        await api.setPushResponse(SyncPushResponse(
            cursor: 11,
            results: [SyncMutationResult(mutationID: "m1", status: "applied", syncSeq: 11)]
        ))
        // Simulate server cursor regression (e.g. DB restore): prevCursor=10, delta.cursor=3
        await api.setPullResponse(forSince: 10, response: SyncPullResponse(cursor: 3, projects: [], sections: [], tasks: []))
        let freshTask = FeitinTask(
            id: "t2", projectID: "p1", createdByUserID: "u1", title: "Fresh",
            sortOrder: 0, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
        )
        await api.setPullResponse(forSince: 0, response: SyncPullResponse(cursor: 3, projects: [], sections: [], tasks: [freshTask]))

        let engine = SyncEngine(api: api, store: store, initialState: LocalState(userID: "u1", cursor: 10))
        try await engine.enqueue(mutation)
        let result = try await engine.syncNow()

        #expect(result.outbox.isEmpty)
        #expect(result.cursor == 3)
        #expect(result.tasks.map(\.id) == ["t2"])

        let pulledCursors = await api.pulledCursors
        #expect(pulledCursors == [10, 0])
    }

    @Test("parseSSECursor parses JSON and plain integer SSE data lines")
    func parseSSECursorLine() {
        #expect(SSEClient.parseSSECursor(from: #"data: {"cursor":42}"#) == 42)
        #expect(SSEClient.parseSSECursor(from: "data: 128") == 128)
        #expect(SSEClient.parseSSECursor(from: "data:   ") == nil)
        #expect(SSEClient.parseSSECursor(from: "data: invalid") == nil)
    }
}
