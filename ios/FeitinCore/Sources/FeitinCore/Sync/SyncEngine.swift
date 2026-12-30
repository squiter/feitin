import Foundation

public func mergePullIntoState(_ state: LocalState, delta: SyncPullResponse) -> LocalState {
    var next = state
    next.cursor = delta.cursor

    var projectsByID = Dictionary(uniqueKeysWithValues: next.projects.map { ($0.id, $0) })
    for project in delta.projects {
        if project.deletedAt != nil {
            projectsByID.removeValue(forKey: project.id)
        } else {
            projectsByID[project.id] = project
        }
    }

    var sectionsByID = Dictionary(uniqueKeysWithValues: next.sections.map { ($0.id, $0) })
    for section in delta.sections {
        if section.deletedAt != nil {
            sectionsByID.removeValue(forKey: section.id)
        } else {
            sectionsByID[section.id] = section
        }
    }

    var tasksByID = Dictionary(uniqueKeysWithValues: next.tasks.map { ($0.id, $0) })
    for task in delta.tasks {
        if task.deletedAt != nil {
            tasksByID.removeValue(forKey: task.id)
        } else {
            tasksByID[task.id] = task
        }
    }

    if let incoming = delta.comments {
        var commentsByID = Dictionary(uniqueKeysWithValues: (next.comments ?? []).map { ($0.id, $0) })
        for comment in incoming {
            if comment.deletedAt != nil {
                commentsByID.removeValue(forKey: comment.id)
            } else {
                commentsByID[comment.id] = comment
            }
        }
        next.comments = Array(commentsByID.values)
    }

    if let revoked = delta.revokedProjectIDs, !revoked.isEmpty {
        let revokedSet = Set(revoked)
        // Cached and incoming tasks: a task may be tombstoned by this very delta.
        // A task that this delta moved to a list the user still has keeps its comments.
        let revokedTaskIDs = Set((state.tasks + delta.tasks).filter { revokedSet.contains($0.projectID) }.map(\.id))
            .filter { id in tasksByID[id].map { revokedSet.contains($0.projectID) } ?? true }
        next.comments?.removeAll { revokedTaskIDs.contains($0.taskID) }
        for id in revokedSet {
            projectsByID.removeValue(forKey: id)
        }
        sectionsByID = sectionsByID.filter { !revokedSet.contains($0.value.projectID) }
        tasksByID = tasksByID.filter { !revokedSet.contains($0.value.projectID) }
    }

    next.projects = Array(projectsByID.values)
    next.sections = Array(sectionsByID.values)
    next.tasks = Array(tasksByID.values)
    return next
}

/// The queued changes could not all be sent, so the operation was not attempted.
public struct PendingChangesNotSentError: Error, Equatable {
    public init() {}
}

/// Outcome of a server operation that replaces the account's data.
public struct DataReplacement<Value: Sendable>: Sendable {
    public let value: Value
    public let state: LocalState
    /// False when the operation succeeded but the new data could not be downloaded yet.
    public let isRefreshed: Bool
}

public actor SyncEngine {
    /// Server limits for one push request (`logic.MaxSyncBatchSize`, `maxJSONBodyBytes`).
    private static let maxBatchCount = 100
    private static let maxBatchBytes = 64 * 1024
    /// Push result statuses after which the server never needs the mutation again.
    private static let settledStatuses: Set<String> = ["applied", "already_applied", "rejected"]

    private let api: any FeitinAPI
    private let store: OfflineStore
    private let userID: String?
    private var state = LocalState()
    private var isLoaded = false
    private var isInvalidated = false
    private var rejections: [SyncMutationResult] = []
    private var lastWork: Task<Void, Never>?
    private var queuedSync: Task<LocalState, any Error>?

    /// The persisted state is read before the first use. A cache owned by a user
    /// other than `userID` is discarded; pass `nil` when the owner is unknown.
    public init(api: any FeitinAPI, store: OfflineStore, userID: String? = nil) {
        self.api = api
        self.store = store
        self.userID = userID
    }

    /// The state in memory; empty until `load()` or another operation has read the store.
    public func currentState() -> LocalState {
        state
    }

    public func load() async throws -> LocalState {
        try await loadIfNeeded()
        return state
    }

    /// Records the signed-in user, discarding a cache that belongs to someone else.
    public func bind(userID: String) async throws {
        try await loadIfNeeded()
        guard state.userID != userID else { return }
        if state.userID == nil {
            state.userID = userID
        } else {
            state = LocalState(userID: userID)
        }
        try await persist()
    }

    /// Ends this session: the engine no longer reads or writes the store.
    public func invalidate() {
        isInvalidated = true
    }

    /// Mutations dropped since the last call because the server will never accept them.
    public func takeRejections() -> [SyncMutationResult] {
        defer { rejections = [] }
        return rejections
    }

    public func enqueue(_ mutation: SyncMutation) async throws {
        try await loadIfNeeded()
        state.outbox.append(mutation)
        try await persist()
    }

    /// Syncs never overlap. Callers arriving while one runs share a single follow-up,
    /// which starts after their call and therefore covers their mutations.
    @discardableResult
    public func syncNow() async throws -> LocalState {
        if let queuedSync {
            return try await queuedSync.value
        }
        let next = enqueueWork { try await self.performQueuedSync() }
        queuedSync = next
        return try await next.value
    }

    /// Rebuilds the cache from a full pull once every queued change has been sent.
    /// On failure the cache is left as it was.
    public func resync() async throws -> LocalState {
        queuedSync = nil // later syncs must run after this one
        return try await enqueueWork { try await self.performResync() }.value
    }

    /// Sends the queued changes, runs `operation` against the server, then rebuilds the
    /// cache from a full pull. No sync runs meanwhile; changes enqueued meanwhile are kept.
    public func replaceData<Value: Sendable>(
        _ operation: @escaping @Sendable () async throws -> Value
    ) async throws -> DataReplacement<Value> {
        queuedSync = nil
        return try await enqueueWork { try await self.performReplacement(operation) }.value
    }

    /// Runs `work` after everything queued before it has finished.
    private func enqueueWork<Value: Sendable>(
        _ work: @escaping @Sendable () async throws -> Value
    ) -> Task<Value, any Error> {
        let previous = lastWork
        let next = Task {
            await previous?.value
            return try await work()
        }
        lastWork = Task { _ = await next.result }
        return next
    }

    private func performQueuedSync() async throws -> LocalState {
        queuedSync = nil
        return try await performSync()
    }

    private func sendQueuedChanges() async throws {
        try await loadIfNeeded()
        do {
            try await pushOutbox()
        } catch FeitinAPIError.unauthorized {
            throw FeitinAPIError.unauthorized
        } catch {
            throw PendingChangesNotSentError()
        }
        guard state.outbox.isEmpty else { throw PendingChangesNotSentError() }
    }

    private func performResync() async throws -> LocalState {
        try await sendQueuedChanges()
        try await rebuildCache()
        return state
    }

    private func performReplacement<Value: Sendable>(
        _ operation: @Sendable () async throws -> Value
    ) async throws -> DataReplacement<Value> {
        try await sendQueuedChanges()
        let value = try await operation()
        var isRefreshed = true
        do {
            try await rebuildCache()
        } catch {
            // The cache is now wrong; drop it so the next sync downloads everything.
            isRefreshed = false
            state = LocalState(userID: state.userID, outbox: state.outbox)
            try await persist()
        }
        return DataReplacement(value: value, state: state, isRefreshed: isRefreshed)
    }

    private func rebuildCache() async throws {
        let delta = try await api.syncPull(since: 0)
        state = mergePullIntoState(LocalState(userID: state.userID, outbox: state.outbox), delta: delta)
        try await persist()
    }

    private func loadIfNeeded() async throws {
        if isInvalidated { throw CancellationError() }
        if isLoaded { return }
        let persisted = try await store.load(forUserID: userID)
        // Another caller may have finished loading (and appended) while we waited.
        if isLoaded { return }
        state = persisted
        isLoaded = true
    }

    private func persist() async throws {
        if isInvalidated { throw CancellationError() }
        try await store.save(state)
    }

    /// The longest outbox prefix that fits in one request; empty if the first
    /// mutation alone is too large.
    private static func nextBatch(of outbox: [SyncMutation]) throws -> [SyncMutation] {
        let encoder = JSONEncoder()
        var bytes = #"{"mutations":[]}"#.utf8.count
        var count = 0
        for mutation in outbox.prefix(maxBatchCount) {
            bytes += try encoder.encode(mutation.wireValue).count + (count == 0 ? 0 : 1)
            if bytes > maxBatchBytes { break }
            count += 1
        }
        return Array(outbox.prefix(count))
    }

    private func pushOutbox() async throws {
        while !state.outbox.isEmpty {
            let batch = try Self.nextBatch(of: state.outbox)
            if batch.isEmpty {
                let oversized = state.outbox.removeFirst()
                rejections.append(SyncMutationResult(
                    mutationID: oversized.mutationID,
                    status: "rejected",
                    syncSeq: 0,
                    error: "alteração maior que o limite do servidor"
                ))
                try await persist()
                continue
            }

            let response = try await api.syncPush(mutations: batch)
            let settled = response.results.filter { Self.settledStatuses.contains($0.status) }
            let settledIDs = Set(settled.map(\.mutationID))
            state.outbox.removeAll { settledIDs.contains($0.mutationID) }
            rejections += settled.filter { $0.status == "rejected" }
            try await persist()
            // Without progress, leave the rest for the next sync instead of spinning.
            guard batch.contains(where: { settledIDs.contains($0.mutationID) }) else { return }
        }
    }

    private func performSync() async throws -> LocalState {
        try await loadIfNeeded()
        try await pushOutbox()

        let prevCursor = state.cursor
        // A cache without comments is already past them: pull everything until they arrive.
        let delta = try await api.syncPull(since: state.comments == nil ? 0 : prevCursor)

        if delta.cursor < prevCursor {
            try await rebuildCache()
        } else {
            state = mergePullIntoState(state, delta: delta)
            try await persist()
        }
        return state
    }
}
