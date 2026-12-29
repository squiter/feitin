import Foundation
import Observation
import SwiftUI
import FeitinCore


enum AdminLoadState: Equatable {
    case loading
    case loaded
    case failed(String)
}

@MainActor
@Observable
final class AppViewModel {
    enum AuthState: Equatable {
        case signedOut
        case signedIn
    }

    var authState: AuthState = .signedOut
    var serverURL: String = ""
    var userEmail: String = ""
    var currentUser: User?

    var projects: [Project] = []
    var sections: [FeitinSection] = []
    var tasks: [FeitinTask] = []
    /// Comments of each task, oldest first.
    var commentsByTask: [String: [TaskComment]] = [:]
    var outboxCount: Int = 0

    var isSyncing: Bool = false
    var syncError: String?
    var lastSyncedAt: Date?
    var undoBannerMessage: String?

    var passkeys: [PasskeyInfo] = []
    var apiTokens: [APITokenInfo] = []
    var adminUsers: [User] = []
    var lastBackup: BackupFileInfo?
    var serverVersion: String = "—"
    var adminLoadState: AdminLoadState = .loading
    /// The latest change the server refused; it is no longer queued.
    var rejectedChangeMessage: String?
    /// True while a restore, clear or resync runs.
    var isReplacingData = false
    var pendingProjectInvites: [PendingProjectInvite] = []

    var soundEnabled: Bool = true {
        didSet {
            UserDefaults.standard.set(soundEnabled, forKey: "feitin.soundEnabled")
        }
    }

    var localNotificationsEnabled: Bool = true {
        didSet {
            UserDefaults.standard.set(localNotificationsEnabled, forKey: "feitin.localNotificationsEnabled")
            Task { await reconcileNotifications() }
        }
    }

    var dailyDigestEnabled: Bool = true {
        didSet {
            UserDefaults.standard.set(dailyDigestEnabled, forKey: "feitin.dailyDigestEnabled")
            Task { await reconcileNotifications() }
        }
    }

    var dailyDigestTime: String = "08:00" {
        didSet {
            UserDefaults.standard.set(dailyDigestTime, forKey: "feitin.dailyDigestTime")
            Task { await reconcileNotifications() }
        }
    }

    var preferredTheme: String = "dark" {
        didSet {
            UserDefaults.standard.set(preferredTheme, forKey: "feitin.preferredTheme")
        }
    }

    var dailyDigestDate: Date {
        get {
            let parts = dailyDigestTime.split(separator: ":").compactMap { Int($0) }
            let hour = parts.count > 0 ? parts[0] : 8
            let minute = parts.count > 1 ? parts[1] : 0
            return Calendar.current.date(bySettingHour: hour, minute: minute, second: 0, of: Date()) ?? Date()
        }
        set {
            let comps = Calendar.current.dateComponents([.hour, .minute], from: newValue)
            dailyDigestTime = String(format: "%02d:%02d", comps.hour ?? 8, comps.minute ?? 0)
        }
    }

    private let keychain = KeychainStore.shared
    private let notifications = LocalNotificationManager.shared
    private var sseClient: SSEClient?
    private var apiClient: FeitinAPIClient?
    private var syncEngine: SyncEngine?
    private var undoAction: (() async -> Void)?
    private var undoDismissTask: Task<Void, Never>?

    init() {
        self.soundEnabled = UserDefaults.standard.object(forKey: "feitin.soundEnabled") as? Bool ?? true
        self.localNotificationsEnabled = UserDefaults.standard.object(forKey: "feitin.localNotificationsEnabled") as? Bool ?? true
        self.dailyDigestEnabled = UserDefaults.standard.object(forKey: "feitin.dailyDigestEnabled") as? Bool ?? true
        self.dailyDigestTime = UserDefaults.standard.string(forKey: "feitin.dailyDigestTime") ?? "08:00"
        self.preferredTheme = UserDefaults.standard.string(forKey: "feitin.preferredTheme") ?? "system"

        if let savedURL = keychain.get(.serverURL),
           let savedToken = keychain.get(.apiToken),
           !savedURL.isEmpty,
           !savedToken.isEmpty {
            self.serverURL = savedURL
            self.userEmail = keychain.get(.userEmail) ?? ""
            self.currentUser = keychain.get(.userProfile)
                .flatMap { try? JSONDecoder().decode(User.self, from: Data($0.utf8)) }
            configureSession(serverURL: savedURL, token: savedToken)
            self.authState = .signedIn
        }
    }

    var colorSchemeOverride: ColorScheme? {
        switch preferredTheme {
        case "dark": return .dark
        case "light": return .light
        default: return nil
        }
    }

    var inboxProject: Project? {
        projects.first(where: { $0.isInbox && $0.deletedAt == nil })
    }

    var activeProjects: [Project] {
        projects
            .filter { $0.deletedAt == nil }
            .sorted { $0.sortOrder < $1.sortOrder }
    }

    var activeTasks: [FeitinTask] {
        tasks.filter { $0.deletedAt == nil && $0.completedAt == nil }
    }

    func signIn(serverURL rawURL: String, email: String, password: String) async throws {
        let normalizedURL = normalizeServerURL(rawURL)
        guard let url = URL(string: normalizedURL) else {
            throw URLError(.badURL)
        }

        let client = FeitinAPIClient(baseURL: url)
        let user = try await client.login(email: email, password: password)
        let token = client.currentBearerToken() ?? ""

        await completeSignIn(serverURL: normalizedURL, token: token, user: user)
    }

    func register(serverURL: String, email: String, displayName: String, password: String, inviteToken: String) async throws {
        try await authenticate(serverURL: serverURL) {
            try await $0.register(email: email, displayName: displayName, password: password, inviteToken: inviteToken)
        }
    }

    func resetPassword(serverURL: String, token: String, password: String) async throws {
        try await authenticate(serverURL: serverURL) {
            try await $0.resetPassword(token: token, password: password)
        }
    }

    private func authenticate(serverURL rawURL: String, using call: (FeitinAPIClient) async throws -> User) async throws {
        let normalizedURL = normalizeServerURL(rawURL)
        guard let url = URL(string: normalizedURL) else {
            throw URLError(.badURL)
        }
        let client = FeitinAPIClient(baseURL: url)
        let user = try await call(client)
        guard let token = client.currentBearerToken(), !token.isEmpty else {
            throw FeitinAPIError.decodingError("Missing session token")
        }
        await completeSignIn(serverURL: normalizedURL, token: token, user: user)
    }

    func loginWithPasskey(serverURL rawURL: String) async throws {
        let normalizedURL = normalizeServerURL(rawURL)
        guard let url = URL(string: normalizedURL) else {
            throw URLError(.badURL)
        }

        struct BeginResponse: Decodable {
            struct PublicKeyOptions: Decodable {
                let challenge: String
                let rpId: String?
            }
            struct OptionsWrapper: Decodable {
                let publicKey: PublicKeyOptions?
            }
            let challengeID: String
            let challenge: String?
            let rpID: String?
            let options: OptionsWrapper?

            enum CodingKeys: String, CodingKey {
                case challengeID = "challenge_id"
                case challenge
                case rpID = "rp_id"
                case options
            }
        }

        struct FinishResponse: Decodable {
            let sessionToken: String
            let user: User

            enum CodingKeys: String, CodingKey {
                case sessionToken = "session_token"
                case user
            }
        }

        let beginData = try await rawRequest(baseURL: url, path: "/api/v1/auth/passkeys/login/begin", method: "POST", body: Data("{}".utf8), token: nil)
        let begin = try JSONDecoder().decode(BeginResponse.self, from: beginData)
        let challenge = begin.options?.publicKey?.challenge ?? begin.challenge ?? ""
        let rpID = begin.options?.publicKey?.rpId ?? begin.rpID ?? url.host ?? ""

        let manager = PasskeyAuthManager()
        let assertionJSON = try await manager.signInWithPasskey(
            challengeID: begin.challengeID,
            challengeBase64URL: challenge,
            rpID: rpID
        )

        let credentialObj = try JSONSerialization.jsonObject(with: assertionJSON)
        let finishBody = try JSONSerialization.data(withJSONObject: [
            "challenge_id": begin.challengeID,
            "credential": credentialObj
        ])

        let finishData = try await rawRequest(baseURL: url, path: "/api/v1/auth/passkeys/login/finish", method: "POST", body: finishBody, token: nil)
        let finish = try JSONDecoder().decode(FinishResponse.self, from: finishData)

        await completeSignIn(serverURL: normalizedURL, token: finish.sessionToken, user: finish.user)
    }

    func signOut() {
        let logoutURL = URL(string: serverURL)
        let logoutToken = keychain.get(.apiToken)
        let endingStream = sseClient
        let endingEngine = syncEngine
        Task {
            await endingStream?.stop()
            await endingEngine?.invalidate()
            if let logoutURL, let logoutToken, !logoutToken.isEmpty {
                _ = try? await rawRequest(baseURL: logoutURL, path: "/api/v1/auth/logout", method: "POST", body: nil, token: logoutToken)
            }
        }
        keychain.clearAll()
        syncEngine = nil
        sseClient = nil
        apiClient = nil
        currentUser = nil
        syncError = nil
        rejectedChangeMessage = nil
        lastSyncedAt = nil
        serverVersion = "—"
        adminLoadState = .loading
        projects = []
        sections = []
        tasks = []
        commentsByTask = [:]
        outboxCount = 0
        passkeys = []
        apiTokens = []
        adminUsers = []
        lastBackup = nil
        pendingProjectInvites = []
        authState = .signedOut
        Task { await reconcileNotifications() }
    }

    func syncNow() async {
        guard let engine = syncEngine else { return }
        isSyncing = true
        syncError = nil
        defer { isSyncing = false }

        do {
            let state = try await engine.syncNow()
            guard engine === syncEngine else { return }
            publish(state)
            lastSyncedAt = Date()
            await reportRejections(from: engine)
            await reconcileNotifications()
            await refreshPendingProjectInvites()
        } catch {
            guard engine === syncEngine else { return }
            if error as? FeitinAPIError == .unauthorized {
                signOut()
                return
            }
            syncError = error.localizedDescription
            // Show the queued changes while they cannot be pushed.
            let state = await engine.currentState()
            if engine === syncEngine, !state.outbox.isEmpty {
                publish(state)
            }
            await reportRejections(from: engine)
            await reconcileNotifications()
        }
    }

    /// iOS suspends the event stream in the background; reconnecting also syncs.
    /// The badge is refreshed first, since the day may have changed and there may be no connection.
    func appDidBecomeActive() async {
        await reconcileNotifications()
        await startEventStream()
    }

    func refreshPendingProjectInvites() async {
        guard let apiClient else { return }
        if let invites = try? await apiClient.listPendingProjectInvites() {
            self.pendingProjectInvites = invites
        }
    }

    func acceptProjectInvite(_ invite: PendingProjectInvite) async {
        guard let apiClient else { return }
        do {
            _ = try await apiClient.acceptProjectShareInvite(inviteID: invite.id)
            pendingProjectInvites.removeAll { $0.id == invite.id }
            await syncNow()
        } catch {
            syncError = error.localizedDescription
        }
    }

    func declineProjectInvite(_ invite: PendingProjectInvite) async {
        guard let apiClient else { return }
        do {
            try await apiClient.declineProjectShareInvite(inviteID: invite.id)
            pendingProjectInvites.removeAll { $0.id == invite.id }
        } catch {
            syncError = error.localizedDescription
        }
    }

    func listProjectShares(projectID: String) async throws -> ProjectSharesResponse {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        return try await apiClient.listProjectShares(projectID: projectID)
    }

    func shareProject(projectID: String, email: String) async throws -> ShareProjectResult {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        return try await apiClient.shareProject(projectID: projectID, email: email)
    }

    func removeProjectMember(projectID: String, userID: String) async throws {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        try await apiClient.removeProjectMember(projectID: projectID, userID: userID)
    }

    func revokeProjectShareInvite(projectID: String, inviteID: String) async throws {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        try await apiClient.revokeProjectShareInvite(projectID: projectID, inviteID: inviteID)
    }

    func leaveProject(_ project: Project) async throws {
        guard let apiClient, let userID = currentUser?.id else { throw FeitinAPIError.unauthorized }
        try await apiClient.removeProjectMember(projectID: project.id, userID: userID)
        await syncNow()
    }

    func addTaskFromQuickAdd(
        _ input: String,
        defaultProjectID: String? = nil,
        defaultSectionID: String? = nil,
        defaultDueDate: String? = nil
    ) async {
        let parsed = QuickAddParser.parse(input, projects: activeProjects, sections: sections)
            .applyingDefaults(projectID: defaultProjectID, sectionID: defaultSectionID, dueDate: defaultDueDate)
        let trimmedTitle = parsed.title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedTitle.isEmpty else { return }

        let targetProjectID = parsed.projectID ?? inboxProject?.id ?? activeProjects.first?.id ?? "inbox"
        let now = ISO8601DateFormatter().string(from: Date())
        let taskID = UUID().uuidString.lowercased()
        let nextOrder = (tasks.map(\.sortOrder).max() ?? 0) + 1
        let task = FeitinTask(
            id: taskID,
            projectID: targetProjectID,
            sectionID: parsed.sectionID,
            createdByUserID: currentUser?.id ?? "local",
            title: trimmedTitle,
            description: nil,
            priority: parsed.priority,
            labels: parsed.labels,
            dueDate: parsed.dueDate,
            dueTime: parsed.dueTime,
            deadlineDate: nil,
            recurrence: parsed.recurrence,
            completedAt: nil,
            sortOrder: nextOrder,
            createdAt: now,
            updatedAt: now,
            deletedAt: nil
        )

        tasks.append(task)
        guard let syncEngine else {
            await reconcileNotifications()
            return
        }

        try? await syncEngine.enqueue(.taskUpsert(task, mutationID: UUID().uuidString.lowercased()))
        await reconcileNotifications()
        await syncNow()
    }

    func toggleComplete(_ task: FeitinTask) async {
        guard let syncEngine else { return }
        let wasCompleted = task.completedAt != nil
        let mutType = wasCompleted ? "task.reopen" : "task.complete"
        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: mutType,
            entityID: task.id
        )
        try? await syncEngine.enqueue(mut)
        setUndo(message: wasCompleted ? "Tarefa reaberta" : "Tarefa concluída") { [weak self] in
            guard let self, let syncEngine = self.syncEngine else { return }
            let undoMut = SyncMutation(
                mutationID: UUID().uuidString.lowercased(),
                type: wasCompleted ? "task.complete" : "task.reopen",
                entityID: task.id
            )
            try? await syncEngine.enqueue(undoMut)
            await self.reconcileNotifications()
            await self.syncNow()
        }
        await reconcileNotifications()
        await syncNow()
    }

    func updateTask(_ task: FeitinTask) async {
        guard let syncEngine else { return }
        if let idx = tasks.firstIndex(where: { $0.id == task.id }) {
            tasks[idx] = task
        }
        try? await syncEngine.enqueue(.taskUpsert(task, mutationID: UUID().uuidString.lowercased()))
        await reconcileNotifications()
        await syncNow()
    }

    /// Only the author may edit or delete a comment.
    func isOwnComment(_ comment: TaskComment) -> Bool {
        comment.authorUserID != nil && comment.authorUserID == currentUser?.id
    }

    func addComment(taskID: String, body: String) async {
        await saveComment(id: UUID().uuidString.lowercased(), taskID: taskID, body: body)
    }

    func editComment(_ comment: TaskComment, body: String) async {
        guard TaskComment.normalizedBody(body) != comment.body else { return }
        await saveComment(id: comment.id, taskID: comment.taskID, body: body)
    }

    func deleteComment(_ comment: TaskComment) async {
        await enqueueComment(.commentDelete(commentID: comment.id, mutationID: UUID().uuidString.lowercased()))
    }

    private func saveComment(id: String, taskID: String, body: String) async {
        guard let body = TaskComment.normalizedBody(body) else { return }
        await enqueueComment(.commentUpsert(
            commentID: id, taskID: taskID, body: body, mutationID: UUID().uuidString.lowercased()
        ))
    }

    private func enqueueComment(_ mutation: SyncMutation) async {
        guard let engine = syncEngine else { return }
        try? await engine.enqueue(mutation)
        let state = await engine.currentState()
        guard engine === syncEngine else { return }
        publish(state)
        await syncNow()
    }

    func createProject(name: String, visibility: ProjectVisibility, color: String) async {
        let now = ISO8601DateFormatter().string(from: Date())
        let id = UUID().uuidString.lowercased()
        let nextOrder = (projects.map(\.sortOrder).max() ?? 0) + 1
        let project = Project(
            id: id,
            ownerUserID: currentUser?.id ?? "local",
            name: name,
            visibility: visibility,
            isInbox: false,
            color: color,
            sortOrder: nextOrder,
            createdAt: now,
            updatedAt: now
        )
        projects.append(project)
        guard let syncEngine else { return }
        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: "project.upsert",
            entityID: id,
            name: name,
            visibility: visibility,
            color: color,
            sortOrder: nextOrder
        )
        try? await syncEngine.enqueue(mut)
        await syncNow()
    }

    func deleteProject(_ project: Project) async {
        guard !project.isInbox else { return }
        projects.removeAll { $0.id == project.id }
        guard let syncEngine else { return }
        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: "project.delete",
            entityID: project.id
        )
        try? await syncEngine.enqueue(mut)
        await syncNow()
    }

    func reorderTasks(_ ordered: [FeitinTask]) async {
        for (idx, item) in ordered.enumerated() {
            let newOrder = idx * 10
            if let existingIdx = tasks.firstIndex(where: { $0.id == item.id }) {
                tasks[existingIdx].sortOrder = newOrder
            }
            if let syncEngine {
                let mut = SyncMutation(
                    mutationID: UUID().uuidString.lowercased(),
                    type: "task.upsert",
                    entityID: item.id,
                    sortOrder: newOrder
                )
                try? await syncEngine.enqueue(mut)
            }
        }
        await syncNow()
    }

    func deleteTask(_ task: FeitinTask) async {
        guard let syncEngine else { return }
        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: "task.delete",
            entityID: task.id
        )
        try? await syncEngine.enqueue(mut)
        setUndo(message: "Tarefa excluída") { [weak self] in
            guard let self, let syncEngine = self.syncEngine else { return }
            try? await syncEngine.enqueue(.taskRestore(task, mutationID: UUID().uuidString.lowercased()))
            let state = await syncEngine.currentState()
            guard syncEngine === self.syncEngine else { return }
            self.publish(state)
            await self.reconcileNotifications()
            await self.syncNow()
        }
        await reconcileNotifications()
        await syncNow()
    }

    func undoLastAction() async {
        undoDismissTask?.cancel()
        undoDismissTask = nil
        let action = undoAction
        undoBannerMessage = nil
        undoAction = nil
        await action?()
    }

    private func setUndo(message: String, action: @escaping () async -> Void) {
        undoDismissTask?.cancel()
        undoBannerMessage = message
        undoAction = action
        undoDismissTask = Task {
            try? await Task.sleep(nanoseconds: 5_000_000_000)
            if !Task.isCancelled {
                self.undoBannerMessage = nil
                self.undoAction = nil
            }
        }
    }

    func updateProject(_ project: Project, name: String, visibility: ProjectVisibility, color: String) async {
        let now = ISO8601DateFormatter().string(from: Date())
        if let idx = projects.firstIndex(where: { $0.id == project.id }) {
            projects[idx].name = name
            projects[idx].visibility = visibility
            projects[idx].color = color
            projects[idx].updatedAt = now
        }
        guard let syncEngine else { return }
        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: "project.upsert",
            entityID: project.id,
            name: name,
            visibility: visibility,
            color: color,
            sortOrder: project.sortOrder
        )
        try? await syncEngine.enqueue(mut)
        await syncNow()
    }

    func createSection(projectID: String, name: String) async {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        let now = ISO8601DateFormatter().string(from: Date())
        let id = UUID().uuidString.lowercased()
        let nextOrder = (sections.filter { $0.projectID == projectID }.map(\.sortOrder).max() ?? 0) + 1
        let section = FeitinSection(
            id: id,
            projectID: projectID,
            name: trimmed,
            sortOrder: nextOrder,
            createdAt: now,
            updatedAt: now,
            deletedAt: nil
        )
        sections.append(section)
        guard let syncEngine else { return }
        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: "section.upsert",
            entityID: id,
            name: trimmed,
            sortOrder: nextOrder,
            projectID: projectID
        )
        try? await syncEngine.enqueue(mut)
        await syncNow()
    }

    func deleteSection(_ section: FeitinSection) async {
        sections.removeAll { $0.id == section.id }
        for idx in tasks.indices where tasks[idx].sectionID == section.id {
            tasks[idx].sectionID = nil
        }
        guard let syncEngine else { return }
        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: "section.delete",
            entityID: section.id
        )
        try? await syncEngine.enqueue(mut)
        await syncNow()
    }

    func rescheduleOverdueToToday() async {
        let formatter = DateFormatter()
        formatter.dateFormat = "yyyy-MM-dd"
        formatter.locale = Locale(identifier: "en_US_POSIX")
        let todayString = formatter.string(from: Date())
        let now = ISO8601DateFormatter().string(from: Date())

        let overdue = activeTasks.filter { task in
            guard let due = task.dueDate else { return false }
            return due < todayString
        }
        guard !overdue.isEmpty else { return }

        for task in overdue {
            if let idx = tasks.firstIndex(where: { $0.id == task.id }) {
                tasks[idx].dueDate = todayString
                tasks[idx].updatedAt = now
            }
            if let syncEngine {
                let mut = SyncMutation(
                    mutationID: UUID().uuidString.lowercased(),
                    type: "task.upsert",
                    entityID: task.id,
                    dueDate: todayString
                )
                try? await syncEngine.enqueue(mut)
            }
        }
        await reconcileNotifications()
        await syncNow()
    }

    /// Server and account, both persisted in the keychain, so it is known right after a relaunch.
    private var reminderScope: String {
        "\(serverURL)|\(userEmail.lowercased())"
    }

    /// Reminders for the task sheet: refreshed from the server, or the device copy when that fails.
    func fetchTaskReminders(taskID: String) async -> [TaskReminderInfo] {
        let scope = reminderScope
        guard let apiClient, let fetched = try? await apiClient.listTaskReminders(taskID: taskID) else {
            return notifications.storedReminders(scope: scope).filter { $0.taskID == taskID }
        }
        guard authState == .signedIn, scope == reminderScope else { return fetched }
        let stored = notifications.storedReminders(scope: scope)
        let kept = NotificationPlanner.remindersToStore(
            fetched: fetched,
            cached: stored.filter { $0.taskID == taskID },
            task: tasks.first { $0.id == taskID }
        )
        notifications.storeReminders(stored.filter { $0.taskID != taskID } + kept, scope: scope)
        await reconcileNotifications()
        return fetched
    }

    /// Creates the reminder on the server and schedules it on this device. The warning is set when
    /// it was saved but this device will not alert.
    func addTaskReminder(taskID: String, remindAt: Date) async throws -> (reminder: TaskReminderInfo, warning: String?) {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        // The picker shows minutes, so the alert fires at the start of the chosen one.
        let minute = Date(timeIntervalSinceReferenceDate: (remindAt.timeIntervalSinceReferenceDate / 60).rounded(.down) * 60)
        guard minute > Date() else { throw ReminderTimeInPastError() }
        let scope = reminderScope
        let created = try await apiClient.createTaskReminder(
            taskID: taskID,
            remindAt: ISO8601DateFormatter().string(from: minute)
        )
        guard authState == .signedIn, scope == reminderScope else { return (created, nil) }
        let stored = notifications.storedReminders(scope: scope).filter { $0.id != created.id }
        notifications.storeReminders(stored + [created], scope: scope)

        var warning: String?
        if !localNotificationsEnabled {
            warning = "Lembrete salvo, mas as notificações locais estão desativadas nos Ajustes do Feitin."
        } else if !(await notifications.requestAuthorization()) {
            warning = "Lembrete salvo, mas permita as notificações do Feitin nos Ajustes do iPhone para receber o alerta."
        }
        await reconcileNotifications()
        return (created, warning)
    }

    func removeTaskReminder(id: String) async throws {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        let scope = reminderScope
        try await apiClient.deleteReminder(id: id)
        notifications.storeReminders(notifications.storedReminders(scope: scope).filter { $0.id != id }, scope: scope)
        await reconcileNotifications()
    }

    func importTodoistCSVFiles(_ files: [(name: String, text: String)]) async -> (projects: Int, tasks: Int) {
        var importedProjects = 0
        var importedTasks = 0
        let now = ISO8601DateFormatter().string(from: Date())

        for file in files {
            let parsed = TodoistImporter.parseCSV(file.text, filename: file.name)
            let targetProjectID: String
            if parsed.isInbox {
                targetProjectID = inboxProject?.id ?? activeProjects.first?.id ?? "inbox"
            } else if let existing = activeProjects.first(where: { $0.name.compare(parsed.name, options: .caseInsensitive) == .orderedSame }) {
                targetProjectID = existing.id
            } else {
                let newID = UUID().uuidString.lowercased()
                let nextOrder = (projects.map(\.sortOrder).max() ?? 0) + 1
                let project = Project(
                    id: newID,
                    ownerUserID: currentUser?.id ?? "local",
                    name: parsed.name,
                    visibility: .personal,
                    isInbox: false,
                    color: "#7C3AED",
                    sortOrder: nextOrder,
                    createdAt: now,
                    updatedAt: now
                )
                projects.append(project)
                importedProjects += 1
                if let syncEngine {
                    let mut = SyncMutation(
                        mutationID: UUID().uuidString.lowercased(),
                        type: "project.upsert",
                        entityID: newID,
                        name: parsed.name,
                        visibility: .personal,
                        color: "#7C3AED",
                        sortOrder: nextOrder
                    )
                    try? await syncEngine.enqueue(mut)
                }
                targetProjectID = newID
            }

            var sectionMap: [String: String] = [:]
            for existing in sections where existing.projectID == targetProjectID && existing.deletedAt == nil {
                sectionMap[existing.name.lowercased()] = existing.id
            }
            for secName in parsed.sections {
                let key = secName.lowercased()
                if sectionMap[key] == nil {
                    let secID = UUID().uuidString.lowercased()
                    let nextOrder = (sections.filter { $0.projectID == targetProjectID }.map(\.sortOrder).max() ?? 0) + 1
                    let sec = FeitinSection(
                        id: secID,
                        projectID: targetProjectID,
                        name: secName,
                        sortOrder: nextOrder,
                        createdAt: now,
                        updatedAt: now,
                        deletedAt: nil
                    )
                    sections.append(sec)
                    sectionMap[key] = secID
                    if let syncEngine {
                        let mut = SyncMutation(
                            mutationID: UUID().uuidString.lowercased(),
                            type: "section.upsert",
                            entityID: secID,
                            name: secName,
                            sortOrder: nextOrder,
                            projectID: targetProjectID
                        )
                        try? await syncEngine.enqueue(mut)
                    }
                }
            }

            for item in parsed.tasks {
                let taskID = UUID().uuidString.lowercased()
                let nextOrder = (tasks.map(\.sortOrder).max() ?? 0) + 1
                let resolvedSectionID = item.sectionName.flatMap { sectionMap[$0.lowercased()] }
                let task = FeitinTask(
                    id: taskID,
                    projectID: targetProjectID,
                    sectionID: resolvedSectionID,
                    createdByUserID: currentUser?.id ?? "local",
                    title: item.title,
                    description: item.description,
                    priority: item.priority ?? 4,
                    labels: item.labels,
                    dueDate: item.dueDate,
                    dueTime: item.dueTime,
                    deadlineDate: item.deadlineDate,
                    recurrence: item.recurrence,
                    completedAt: nil,
                    sortOrder: nextOrder,
                    createdAt: now,
                    updatedAt: now,
                    deletedAt: nil
                )
                tasks.append(task)
                importedTasks += 1
                if let syncEngine {
                    let mut = SyncMutation(
                        mutationID: UUID().uuidString.lowercased(),
                        type: "task.upsert",
                        entityID: taskID,
                        sortOrder: nextOrder,
                        projectID: targetProjectID,
                        sectionID: resolvedSectionID,
                        title: item.title,
                        description: item.description,
                        priority: item.priority ?? 4,
                        labels: item.labels,
                        dueDate: item.dueDate,
                        dueTime: item.dueTime,
                        deadlineDate: item.deadlineDate,
                        recurrence: item.recurrence
                    )
                    try? await syncEngine.enqueue(mut)
                }
            }
        }

        await reconcileNotifications()
        await syncNow()
        return (projects: importedProjects, tasks: importedTasks)
    }

    func reconcileNotifications() async {
        // Await the state before reading anything else, so the snapshot below is current.
        let state = try? await syncEngine?.load()
        let signedIn = authState == .signedIn
        if !signedIn {
            notifications.removeAllStoredReminders()
        }
        let enabled = signedIn && localNotificationsEnabled
        var openTasks: [FeitinTask] = []
        if signedIn, let state {
            openTasks = NotificationPlanner.applyingPendingRemovals(
                to: state.projectingOutbox().tasks,
                outbox: state.outbox
            )
        }
        await notifications.reconcile(
            tasks: openTasks,
            alertsEnabled: enabled,
            reminders: enabled ? notifications.storedReminders(scope: reminderScope) : [],
            dailyDigestEnabled: enabled && dailyDigestEnabled,
            dailyDigestTime: dailyDigestTime
        )
    }

    // MARK: - Security, Data & Admin

    func fetchSecurityData() async {
        guard let apiClient else { return }
        if let list = try? await apiClient.listPasskeys() {
            passkeys = list
        }
        if let list = try? await apiClient.listAPITokens() {
            apiTokens = list
        }
    }

    func registerPasskey(name: String) async throws {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else {
            throw URLError(.userAuthenticationRequired)
        }
        let beginData = try await rawRequest(
            baseURL: baseURL,
            path: "/api/v1/auth/passkeys/register/begin",
            method: "POST",
            body: Data("{}".utf8),
            token: token
        )
        guard let beginJSON = try JSONSerialization.jsonObject(with: beginData) as? [String: Any],
              let challengeID = beginJSON["challenge_id"] as? String,
              let options = beginJSON["options"] as? [String: Any],
              let publicKey = (options["publicKey"] as? [String: Any]) ?? options as [String: Any]?,
              let challenge = publicKey["challenge"] as? String,
              let userObj = publicKey["user"] as? [String: Any],
              let userID = userObj["id"] as? String else {
            throw PasskeyAuthError.invalidChallenge
        }
        let rpObj = publicKey["rp"] as? [String: Any]
        let rpID = (rpObj?["id"] as? String) ?? baseURL.host ?? "localhost"
        let userName = (userObj["name"] as? String) ?? userEmail

        let credentialData = try await PasskeyAuthManager().registerPasskey(
            challengeBase64URL: challenge,
            rpID: rpID,
            userName: userName,
            userIDBase64URL: userID
        )
        guard let credentialObj = try JSONSerialization.jsonObject(with: credentialData) as? [String: Any] else {
            throw PasskeyAuthError.invalidResponseEncoding
        }
        let trimmedName = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let finishPayload: [String: Any] = [
            "challenge_id": challengeID,
            "name": trimmedName.isEmpty ? "iPhone" : trimmedName,
            "credential": credentialObj
        ]
        let finishBody = try JSONSerialization.data(withJSONObject: finishPayload)
        _ = try await rawRequest(
            baseURL: baseURL,
            path: "/api/v1/auth/passkeys/register/finish",
            method: "POST",
            body: finishBody,
            token: token
        )
        await fetchSecurityData()
    }

    func deletePasskey(id: String) async throws {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else { return }
        _ = try await rawRequest(baseURL: baseURL, path: "/api/v1/auth/passkeys/\(id)", method: "DELETE", body: nil, token: token)
        passkeys.removeAll { $0.id == id }
    }

    func createAPIToken(name: String) async throws -> String {
        guard let apiClient else { throw URLError(.userAuthenticationRequired) }
        let created = try await apiClient.createAPIToken(name: name)
        apiTokens.insert(created.token, at: 0)
        return created.rawToken
    }

    func revokeAPIToken(id: String) async throws {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else { return }
        _ = try await rawRequest(baseURL: baseURL, path: "/api/v1/auth/tokens/\(id)", method: "DELETE", body: nil, token: token)
        apiTokens.removeAll { $0.id == id }
    }

    func exportAccountData() async throws -> Data {
        guard let apiClient else { throw URLError(.userAuthenticationRequired) }
        return try await apiClient.exportAccountJSON()
    }

    /// Restores a backup and returns the message to show.
    func restoreAccountData(_ data: Data) async -> String {
        await replaceData(failure: "Não foi possível restaurar o backup.") {
            try await $0.importAccountJSON(data: data).message
        }
    }

    /// Deletes everything the account created; the session stays signed in.
    func clearAccount() async -> String {
        await replaceData(failure: "Não foi possível limpar os dados da conta.") {
            try await $0.clearAccountData().message
        }
    }

    func resyncLocalCache() async -> String {
        let failure = "Não foi possível ressincronizar."
        guard !isReplacingData, let engine = syncEngine else { return failure }
        isReplacingData = true
        defer { isReplacingData = false }
        do {
            let state = try await engine.resync()
            await adopt(state, from: engine, isComplete: true)
            return "Cache local ressincronizado."
        } catch {
            return dataErrorMessage(error, from: engine, failure: failure)
        }
    }

    private func replaceData(
        failure: String,
        _ operation: @escaping @Sendable (FeitinAPIClient) async throws -> String
    ) async -> String {
        guard !isReplacingData, let engine = syncEngine, let apiClient else { return failure }
        isReplacingData = true
        defer { isReplacingData = false }
        do {
            let outcome = try await engine.replaceData { try await operation(apiClient) }
            await adopt(outcome.state, from: engine, isComplete: outcome.isRefreshed)
            if outcome.isRefreshed { return outcome.value }
            return outcome.value + " A tela será atualizada na próxima sincronização."
        } catch {
            return dataErrorMessage(error, from: engine, failure: failure)
        }
    }

    /// Shows a rebuilt cache. When it is complete, reminders of vanished tasks are forgotten.
    private func adopt(_ state: LocalState, from engine: SyncEngine, isComplete: Bool) async {
        guard engine === syncEngine else { return }
        publish(state)
        if isComplete {
            syncError = nil
            lastSyncedAt = Date()
            let taskIDs = Set(tasks.map(\.id))
            let kept = notifications.storedReminders(scope: reminderScope).filter { taskIDs.contains($0.taskID) }
            notifications.storeReminders(kept, scope: reminderScope)
        }
        await reportRejections(from: engine)
        await reconcileNotifications()
    }

    private func dataErrorMessage(_ error: any Error, from engine: SyncEngine, failure: String) -> String {
        switch error {
        case is PendingChangesNotSentError:
            return "\(failure) Há alterações pendentes que não puderam ser enviadas. Verifique a conexão e tente de novo."
        case FeitinAPIError.unauthorized:
            if engine === syncEngine { signOut() }
            return "Sessão expirada. Entre novamente."
        case FeitinAPIError.httpError(statusCode: 400, message: _):
            return "\(failure) O servidor não aceitou os dados enviados."
        case is URLError:
            return "\(failure) Verifique a conexão e tente de novo."
        default:
            return failure
        }
    }

    func fetchAdminOverview() async {
        guard currentUser?.role == .admin, let apiClient else { return }
        adminLoadState = .loading
        do {
            async let users = apiClient.listAdminUsers()
            async let backups = apiClient.listAdminBackups()
            async let version = apiClient.getAdminVersion()
            let loaded = try await (users: users, backups: backups, version: version)
            adminUsers = loaded.users
            lastBackup = loaded.backups.first
            serverVersion = loaded.version.current
            adminLoadState = .loaded
        } catch {
            adminLoadState = .failed(error.localizedDescription)
        }
    }

    /// An invite for a new, independent account.
    func createInvite() async throws -> String {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        let invite = try await apiClient.createInvite(scope: UserScope.isolated.rawValue)
        return "\(serverURL)/?invite=\(invite.token)"
    }

    func resetUserPassword(userID: String) async throws -> String {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        let reset = try await apiClient.createPasswordReset(userID: userID)
        return "\(serverURL)/?reset=\(reset.token)"
    }

    func deleteUser(userID: String) async throws {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        try await apiClient.deleteAdminUser(id: userID)
        adminUsers.removeAll { $0.id == userID }
    }

    func createBackup() async throws {
        guard let apiClient else { throw FeitinAPIError.unauthorized }
        lastBackup = try await apiClient.createAdminBackup()
    }

    // MARK: - Private

    private func completeSignIn(serverURL: String, token: String, user: User) async {
        keychain.set(serverURL, for: .serverURL)
        keychain.set(token, for: .apiToken)
        saveProfile(user)

        self.serverURL = serverURL
        configureSession(serverURL: serverURL, token: token)
        self.authState = .signedIn

        _ = await notifications.requestAuthorization()
        await syncNow()
    }

    private func saveProfile(_ user: User) {
        currentUser = user
        userEmail = user.email
        keychain.set(user.email, for: .userEmail)
        if let data = try? JSONEncoder().encode(user) {
            keychain.set(String(decoding: data, as: UTF8.self), for: .userProfile)
        }
    }

    private func configureSession(serverURL: String, token: String) {
        guard let url = URL(string: serverURL) else { return }
        let client = FeitinAPIClient(baseURL: url, bearerToken: token)
        let storeURL = FileManager.default
            .urls(for: .applicationSupportDirectory, in: .userDomainMask)
            .first!
            .appendingPathComponent("feitin-state.json")
        let offlineStore = OfflineStore(fileURL: storeURL)
        self.apiClient = client
        self.syncEngine = SyncEngine(api: client, store: offlineStore, userID: currentUser?.id)
        self.sseClient = SSEClient(baseURL: url, bearerToken: token)

        Task {
            await reloadFromStore()
            await reconcileNotifications()
            await startEventStream()
        }
    }

    private func reloadFromStore() async {
        guard let engine = syncEngine else { return }
        do {
            let state = try await engine.load()
            if engine === syncEngine { publish(state) }
        } catch {
            if engine === syncEngine { syncError = error.localizedDescription }
        }
    }

    private func publish(_ state: LocalState) {
        let visible = state.projectingOutbox()
        projects = visible.projects
        sections = visible.sections
        tasks = visible.tasks
        commentsByTask = Dictionary(grouping: visible.comments ?? [], by: \.taskID)
            .mapValues { $0.sorted(by: TaskComment.oldestFirst) }
        outboxCount = state.outbox.count
    }

    private func reportRejections(from engine: SyncEngine) async {
        guard let rejected = await engine.takeRejections().last, engine === syncEngine else { return }
        rejectedChangeMessage = "O servidor recusou uma alteração: \(rejected.error ?? "sem detalhes")"
    }

    private func startEventStream() async {
        guard let engine = syncEngine, let sseClient else { return }
        await sseClient.start { [weak self] signal in
            await self?.handle(signal, from: engine)
        }
    }

    private func handle(_ signal: SSESignal, from engine: SyncEngine) async {
        guard engine === syncEngine else { return }
        switch signal {
        case .connected:
            await refreshProfile()
            await syncNow()
        case .changed:
            await syncNow()
        case .unauthorized:
            signOut()
        }
    }

    /// Only a 401 ends the session; any other failure keeps the cached profile
    /// until the next connection.
    private func refreshProfile() async {
        guard let apiClient, let engine = syncEngine else { return }
        do {
            let user = try await apiClient.me()
            guard engine === syncEngine else { return }
            saveProfile(user)
            try await engine.bind(userID: user.id)
        } catch {
            guard engine === syncEngine else { return }
            if error as? FeitinAPIError == .unauthorized {
                signOut()
            }
        }
    }

    private func rawRequest(baseURL: URL, path: String, method: String, body: Data?, token: String?) async throws -> Data {
        guard let url = URL(string: path, relativeTo: baseURL) else {
            throw URLError(.badURL)
        }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let token, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        } else {
            request.setValue("bearer", forHTTPHeaderField: "X-Feitin-Session-Mode")
            if let scheme = baseURL.scheme, let host = baseURL.host {
                let portPart = baseURL.port.map { ":\($0)" } ?? ""
                request.setValue("\(scheme)://\(host)\(portPart)", forHTTPHeaderField: "Origin")
            }
        }
        if let body {
            request.httpBody = body
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        let (data, response) = try await URLSession.shared.data(for: request)
        guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
            throw URLError(.badServerResponse)
        }
        return data
    }

    private func normalizeServerURL(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.hasPrefix("http://") || trimmed.hasPrefix("https://") {
            return trimmed.hasSuffix("/") ? String(trimmed.dropLast()) : trimmed
        }
        return "https://\(trimmed)"
    }
}
