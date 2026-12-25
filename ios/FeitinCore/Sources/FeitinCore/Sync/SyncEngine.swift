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

    if let revoked = delta.revokedProjectIDs, !revoked.isEmpty {
        let revokedSet = Set(revoked)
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

public actor SyncEngine {
    private let api: any FeitinAPI
    private let store: OfflineStore
    private var state: LocalState

    public init(api: any FeitinAPI, store: OfflineStore, initialState: LocalState = LocalState()) {
        self.api = api
        self.store = store
        self.state = initialState
    }

    public func currentState() -> LocalState {
        state
    }

    public func load(forUserID userID: String?) async throws -> LocalState {
        state = try await store.load(forUserID: userID)
        return state
    }

    public func enqueue(_ mutation: SyncMutation) async throws {
        state.outbox.append(mutation)
        try await store.save(state)
    }

    @discardableResult
    public func syncNow() async throws -> LocalState {
        if !state.outbox.isEmpty {
            let pushResp = try await api.syncPush(mutations: state.outbox)
            let acknowledgedIDs = Set(
                pushResp.results
                    .filter { $0.status == "applied" || $0.status == "duplicate" }
                    .map(\.mutationID)
            )
            state.outbox.removeAll { acknowledgedIDs.contains($0.mutationID) }
            try await store.save(state)
        }

        let prevCursor = state.cursor
        let delta = try await api.syncPull(since: prevCursor)

        if delta.cursor < prevCursor {
            let fullDelta = try await api.syncPull(since: 0)
            let resetState = LocalState(
                userID: state.userID,
                cursor: 0,
                projects: [],
                sections: [],
                tasks: [],
                outbox: state.outbox
            )
            state = mergePullIntoState(resetState, delta: fullDelta)
        } else {
            state = mergePullIntoState(state, delta: delta)
        }

        try await store.save(state)
        return state
    }
}
