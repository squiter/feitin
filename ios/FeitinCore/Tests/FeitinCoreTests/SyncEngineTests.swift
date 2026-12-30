import Foundation
import Testing
@testable import FeitinCore

private actor MockFeitinAPI: FeitinAPI {
    var pullResponses: [Int64: SyncPullResponse] = [:]
    var pushResponse: SyncPushResponse = SyncPushResponse(cursor: 0, results: [])
    var pulledCursors: [Int64] = []
    var pushedBatches: [[SyncMutation]] = []
    /// When set, every pushed mutation gets a result with its mapped status.
    var pushStatuses: (@Sendable (SyncMutation) -> String)?
    var pushDelay: Duration = .zero

    func setPushStatuses(delay: Duration = .zero, _ statuses: @escaping @Sendable (SyncMutation) -> String) {
        pushStatuses = statuses
        pushDelay = delay
    }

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
        try await Task.sleep(for: pushDelay)
        guard let pushStatuses else { return pushResponse }
        return SyncPushResponse(cursor: 0, results: mutations.map {
            SyncMutationResult(mutationID: $0.mutationID, status: pushStatuses($0), syncSeq: 0)
        })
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
    func importAccountJSON(data: Data) async throws -> AccountImportSummary {
        AccountImportSummary(
            importedProjects: 0, importedSections: 0, importedTasks: 0,
            skippedProjects: 0, skippedSections: 0, skippedTasks: 0
        )
    }
    func clearAccountData() async throws -> AccountClearSummary {
        AccountClearSummary(deletedProjects: 0, deletedSections: 0, deletedTasks: 0)
    }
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

        try await store.save(LocalState(userID: "u1", cursor: 10, comments: []))
        let engine = SyncEngine(api: api, store: store, userID: "u1")
        try await engine.enqueue(mutation)
        let result = try await engine.syncNow()

        #expect(result.outbox.isEmpty)
        #expect(result.cursor == 3)
        #expect(result.tasks.map(\.id) == ["t2"])

        let pulledCursors = await api.pulledCursors
        #expect(pulledCursors == [10, 0])
    }

    private func temporaryStore() -> OfflineStore {
        OfflineStore(fileURL: FileManager.default.temporaryDirectory
            .appendingPathComponent("feitin_engine_\(UUID().uuidString).json"))
    }

    private func upsert(_ id: String, title: String = "T") -> SyncMutation {
        SyncMutation(mutationID: id, type: "task.upsert", entityID: "task-\(id)", projectID: "p1", title: title)
    }

    @Test func relaunchedEngineKeepsTheQueuedOutbox() async throws {
        let store = temporaryStore()
        let api = MockFeitinAPI()
        try await SyncEngine(api: api, store: store, userID: "u1").enqueue(upsert("m1"))

        let relaunched = SyncEngine(api: api, store: store, userID: "u1")
        try await relaunched.enqueue(upsert("m2"))
        await api.setPushStatuses { _ in "applied" }
        try await relaunched.syncNow()

        let pushed = await api.pushedBatches.flatMap { $0 }.map(\.mutationID)
        #expect(pushed == ["m1", "m2"])
        try await store.clear()
    }

    @Test func rejectedAndAlreadyAppliedMutationsLeaveTheQueue() async throws {
        let store = temporaryStore()
        let api = MockFeitinAPI()
        await api.setPushStatuses { $0.mutationID == "bad" ? "rejected" : "already_applied" }
        let engine = SyncEngine(api: api, store: store, userID: "u1")
        try await engine.enqueue(upsert("bad"))
        try await engine.enqueue(upsert("seen"))

        let state = try await engine.syncNow()

        #expect(state.outbox.isEmpty)
        #expect(await engine.takeRejections().map(\.mutationID) == ["bad"])
        try await store.clear()
    }

    @Test func outboxIsPushedWithinTheServerBatchLimits() async throws {
        let store = temporaryStore()
        let api = MockFeitinAPI()
        await api.setPushStatuses { _ in "applied" }
        let engine = SyncEngine(api: api, store: store, userID: "u1")
        for index in 0..<150 {
            try await engine.enqueue(upsert("m\(index)"))
        }
        try await engine.enqueue(upsert("huge", title: String(repeating: "x", count: 70_000)))
        try await engine.enqueue(upsert("last"))

        let state = try await engine.syncNow()

        let batches = await api.pushedBatches
        #expect(batches.allSatisfy { $0.count <= 100 })
        #expect(batches.flatMap { $0 }.map(\.mutationID) == (0..<150).map { "m\($0)" } + ["last"])
        #expect(state.outbox.isEmpty)
        #expect(await engine.takeRejections().map(\.mutationID) == ["huge"])
        try await store.clear()
    }

    @Test func overlappingSyncsPushEveryMutationOnce() async throws {
        let store = temporaryStore()
        let api = MockFeitinAPI()
        await api.setPushStatuses(delay: .milliseconds(100)) { _ in "applied" }
        let engine = SyncEngine(api: api, store: store, userID: "u1")
        try await engine.enqueue(upsert("m1"))

        let first = Task { try await engine.syncNow() }
        while await api.pushedBatches.isEmpty { await Task.yield() }
        try await engine.enqueue(upsert("m2"))
        let second = try await engine.syncNow()
        _ = try await first.value

        let pushed = await api.pushedBatches.flatMap { $0 }.map(\.mutationID)
        #expect(pushed == ["m1", "m2"])
        #expect(second.outbox.isEmpty)
        try await store.clear()
    }

    private func staleTask() -> FeitinTask {
        let stamp = "2026-01-01T00:00:00Z"
        return FeitinTask(id: "stale", projectID: "p1", createdByUserID: "u1", title: "Stale", createdAt: stamp, updatedAt: stamp)
    }

    @Test func replacingDataPushesFirstThenDropsStaleItemsAndKeepsNewChanges() async throws {
        let store = temporaryStore()
        try await store.save(LocalState(userID: "u1", cursor: 9, tasks: [staleTask()], outbox: [upsert("before")]))
        let api = MockFeitinAPI()
        await api.setPushStatuses { _ in "applied" }
        await api.setPullResponse(forSince: 0, response: SyncPullResponse(cursor: 20))
        let engine = SyncEngine(api: api, store: store, userID: "u1")
        let during = upsert("during")

        let outcome = try await engine.replaceData {
            let pushedFirst = await api.pushedBatches.flatMap { $0 }.map(\.mutationID)
            try await engine.enqueue(during)
            return pushedFirst
        }

        #expect(outcome.value == ["before"])
        #expect(outcome.isRefreshed)
        #expect(outcome.state.tasks.isEmpty)
        #expect(outcome.state.cursor == 20)
        #expect(outcome.state.outbox == [during])
        try await store.clear()
    }

    @Test func failedPushAbortsTheReplacement() async throws {
        let store = temporaryStore()
        let cached = LocalState(userID: "u1", cursor: 9, tasks: [staleTask()], outbox: [upsert("m1")])
        try await store.save(cached)
        let api = MockFeitinAPI() // answers with no results, so nothing is acknowledged
        let engine = SyncEngine(api: api, store: store, userID: "u1")

        await #expect(throws: PendingChangesNotSentError.self) {
            _ = try await engine.replaceData { Issue.record("operation must not run") }
        }

        #expect(await engine.currentState() == cached)
        #expect(await api.pulledCursors.isEmpty)
        try await store.clear()
    }

    @Test func accountSummariesDescribeTheOutcome() {
        let fresh = AccountImportSummary(
            importedProjects: 2, importedSections: 1, importedTasks: 5,
            skippedProjects: 0, skippedSections: 3, skippedTasks: 0
        )
        let repeated = AccountImportSummary(
            importedProjects: 0, importedSections: 0, importedTasks: 0,
            skippedProjects: 2, skippedSections: 1, skippedTasks: 5
        )
        #expect(fresh.message == "Restaurado: 2 lista(s), 5 tarefa(s).")
        #expect(repeated.message == "Restaurado: 0 lista(s), 0 tarefa(s). Já existiam: 2 lista(s), 5 tarefa(s).")
        #expect(AccountClearSummary.isConfirmation(" limpar "))
        #expect(!AccountClearSummary.isConfirmation("LIMPA"))
    }

    @Test func bindingAnotherUserDiscardsTheCache() async throws {
        let store = temporaryStore()
        try await store.save(LocalState(userID: "u1", cursor: 9, outbox: [upsert("m1")]))
        let engine = SyncEngine(api: MockFeitinAPI(), store: store)

        try await engine.bind(userID: "u2")

        let persisted = try await store.load(forUserID: nil)
        #expect(persisted == LocalState(userID: "u2"))
        try await store.clear()
    }

    @Test func projectionShowsQueuedChangesOverTheCache() {
        let stamp = "2026-01-01T00:00:00Z"
        let existing = FeitinTask(id: "t1", projectID: "p1", createdByUserID: "u1", title: "Old", createdAt: stamp, updatedAt: stamp)
        let doomed = FeitinTask(id: "t2", projectID: "p1", createdByUserID: "u1", title: "Gone", createdAt: stamp, updatedAt: stamp)
        let state = LocalState(userID: "u1", tasks: [existing, doomed], outbox: [
            SyncMutation(mutationID: "m1", type: "task.complete", entityID: "t1"),
            SyncMutation(mutationID: "m2", type: "task.delete", entityID: "t2"),
            upsert("m3", title: "New"),
        ])

        let visible = state.projectingOutbox()

        #expect(visible.tasks.map(\.id) == ["t1", "task-m3"])
        #expect(visible.tasks.first?.isCompleted == true)
        #expect(visible.tasks.last?.title == "New")
    }

    private func comment(_ id: String, task: String = "t1", body: String = "Server", deletedAt: String? = nil) -> TaskComment {
        let stamp = "2026-01-01T00:00:00Z"
        return TaskComment(
            id: id, taskID: task, authorUserID: "u1", authorName: "Ana", body: body,
            createdAt: stamp, updatedAt: stamp, deletedAt: deletedAt
        )
    }

    @Test func cacheFromAnEarlierVersionPullsFromZeroUntilCommentsArrive() async throws {
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent("feitin_upgrade_\(UUID().uuidString).json")
        defer { try? FileManager.default.removeItem(at: url) }
        // Written by the previous version: no comments, no code, one queued change.
        try Data(#"""
        {"user_id":"u1","cursor":9,"projects":[],"sections":[],
         "tasks":[{"id":"t1","project_id":"p1","created_by_user_id":"u1","title":"Cached","sort_order":0,
                   "created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}],
         "outbox":[{"mutation_id":"m1","type":"task.complete","entity_id":"t1"}]}
        """#.utf8).write(to: url)
        let store = OfflineStore(fileURL: url)
        let api = MockFeitinAPI() // an older server: no comments, and the push is not acknowledged
        await api.setPullResponse(forSince: 0, response: SyncPullResponse(cursor: 9))
        let engine = SyncEngine(api: api, store: store, userID: "u1")

        let onOldServer = try await engine.syncNow()
        #expect(onOldServer.comments == nil)
        #expect(onOldServer.tasks.map(\.id) == ["t1"])
        #expect(onOldServer.outbox.map(\.mutationID) == ["m1"])

        var coded = onOldServer.tasks[0]
        coded.code = "FED-01"
        await api.setPullResponse(forSince: 0, response: SyncPullResponse(cursor: 12, tasks: [coded], comments: [comment("c1")]))
        _ = try await engine.syncNow()
        _ = try await engine.syncNow()

        let persisted = try await store.load(forUserID: "u1")
        #expect(persisted.tasks.first?.code == "FED-01")
        #expect(persisted.comments?.map(\.id) == ["c1"])
        #expect(persisted.outbox.map(\.mutationID) == ["m1"])
        #expect(await api.pulledCursors == [0, 0, 12])
    }

    @Test func pendingCommentChangesWinOverThePulledCopy() {
        let cached = LocalState(userID: "u1", outbox: [
            .commentUpsert(commentID: "c1", taskID: "t1", body: "Mine", mutationID: "m1"),
            .commentDelete(commentID: "c2", mutationID: "m2"),
        ], comments: [comment("c1"), comment("c2")])
        let delta = SyncPullResponse(cursor: 5, comments: [
            comment("c1", body: "Theirs"), comment("c2", body: "Theirs"),
        ])

        let merged = mergePullIntoState(cached, delta: delta)

        #expect(merged.projectingOutbox().comments?.map(\.body) == ["Mine"])
        let tombstoned = mergePullIntoState(merged, delta: SyncPullResponse(
            cursor: 6, comments: [comment("c1", deletedAt: "2026-01-02T00:00:00Z")]
        ))
        #expect(tombstoned.comments?.map(\.id) == ["c2"])
    }

    @Test func revokingAProjectEvictsTheCommentsOfItsTasks() {
        let stamp = "2026-01-01T00:00:00Z"
        let tasks = ["p1", "p2"].map {
            FeitinTask(id: "task-\($0)", projectID: $0, createdByUserID: "u1", title: "T", createdAt: stamp, updatedAt: stamp)
        }
        let state = LocalState(
            userID: "u1", tasks: tasks,
            comments: [comment("kept", task: "task-p1"), comment("gone", task: "task-p2")]
        )

        let merged = mergePullIntoState(state, delta: SyncPullResponse(cursor: 2, revokedProjectIDs: ["p2"], comments: []))

        #expect(merged.comments?.map(\.id) == ["kept"])
    }

    @Test func aTaskMovedOutOfARevokedProjectKeepsItsComments() {
        let stamp = "2026-01-01T00:00:00Z"
        let task = { (project: String) in
            FeitinTask(id: "t1", projectID: project, createdByUserID: "u1", title: "T", createdAt: stamp, updatedAt: stamp)
        }
        let state = LocalState(userID: "u1", tasks: [task("erased")], comments: [comment("kept", task: "t1")])

        let merged = mergePullIntoState(state, delta: SyncPullResponse(
            cursor: 2, tasks: [task("copy")], revokedProjectIDs: ["erased"], comments: []
        ))

        #expect(merged.tasks.map(\.projectID) == ["copy"])
        #expect(merged.comments?.map(\.id) == ["kept"])
    }

    @Test func offlineCommentChangesShowAndSurviveRelaunch() async throws {
        let store = temporaryStore()
        try await store.save(LocalState(userID: "u1", comments: [comment("old")]))
        let engine = SyncEngine(api: MockFeitinAPI(), store: store, userID: "u1")
        let created = Date(timeIntervalSince1970: 1_800_000_000)
        try await engine.enqueue(.commentUpsert(commentID: "new", taskID: "t1", body: "Draft", mutationID: "m1", now: created))
        try await engine.enqueue(.commentUpsert(
            commentID: "new", taskID: "t1", body: "Final\nline", mutationID: "m2", now: created.addingTimeInterval(60)
        ))
        try await engine.enqueue(.commentDelete(commentID: "old", mutationID: "m3"))

        let visible = try await store.load(forUserID: "u1").projectingOutbox()

        let added = try #require(visible.comments?.first)
        #expect(visible.comments?.count == 1)
        #expect(added.body == "Final\nline")
        #expect(added.authorUserID == "u1")
        #expect(added.createdAt == ISO8601DateFormatter().string(from: created))
        #expect(added.isEdited)
        try await store.clear()
    }

    @Test func commentMutationsSendOnlyContractFields() throws {
        let mutation = SyncMutation.commentUpsert(commentID: "c1", taskID: "t1", body: "Oi", mutationID: "m1")
        let object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(mutation.wireValue))
        let keys = try #require(object as? [String: Any]).keys
        #expect(Set(keys) == ["mutation_id", "type", "entity_id", "task_id", "body"])
    }

    @Test func restoringADeletedTaskKeepsItsIdentityCodeAndComments() throws {
        let stamp = "2026-01-01T00:00:00Z"
        let task = FeitinTask(
            id: "t1", projectID: "p1", createdByUserID: "u1", title: "Back",
            createdAt: stamp, updatedAt: stamp, code: "FED-01"
        )
        let delete = SyncMutation(mutationID: "m1", type: "task.delete", entityID: "t1")
        let restore = SyncMutation.taskRestore(task, mutationID: "m2")

        // Delete still queued, then delete already pushed and pulled.
        for state in [
            LocalState(userID: "u1", tasks: [task], outbox: [delete, restore], comments: [comment("c1")]),
            LocalState(userID: "u1", outbox: [restore], comments: [comment("c1")]),
        ] {
            let relaunched = try JSONDecoder().decode(LocalState.self, from: JSONEncoder().encode(state))
            let visible = relaunched.projectingOutbox()
            #expect(visible.tasks == [task])
            #expect(visible.comments?.map(\.id) == ["c1"])
        }

        let object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(restore.wireValue))
        let keys = try #require(object as? [String: Any]).keys
        #expect(Set(keys) == ["mutation_id", "type", "entity_id"])
    }

    @Test func eventStreamParserReportsReconnectsAndChanges() {
        // AsyncBytes.lines omits the blank separators between events.
        var parser = SSELineParser()
        let lines = ["event: ready", #"data: {"status":"connected"}"#, ": keepalive", "event: sync", #"data: {"cursor":7}"#]
        let signals = lines.compactMap { parser.consume($0) }
        #expect(signals == [.connected, .changed(cursor: 7)])
    }

    @Test("parseSSECursor parses JSON and plain integer SSE data lines")
    func parseSSECursorLine() {
        #expect(SSEClient.parseSSECursor(from: #"data: {"cursor":42}"#) == 42)
        #expect(SSEClient.parseSSECursor(from: "data: 128") == 128)
        #expect(SSEClient.parseSSECursor(from: "data:   ") == nil)
        #expect(SSEClient.parseSSECursor(from: "data: invalid") == nil)
    }
}
