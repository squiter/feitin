import Foundation
import Observation
import SwiftUI
import FeitinCore


struct AdminUser: Codable, Sendable, Identifiable, Equatable {
    let id: String
    let email: String
    let displayName: String?
    let role: String
    let scope: String

    enum CodingKeys: String, CodingKey {
        case id
        case email
        case displayName = "display_name"
        case role
        case scope
    }
}

struct AdminBackupInfo: Codable, Sendable, Equatable {
    let filename: String
    let createdAt: String
    let sizeBytes: Int64?

    enum CodingKeys: String, CodingKey {
        case filename
        case createdAt = "created_at"
        case sizeBytes = "size_bytes"
    }
}

private actor SSEStreamClient {
    private var task: Task<Void, Never>?

    func start(baseURL: URL, token: String, onEvent: @escaping @Sendable () async -> Void) {
        stop()
        task = Task {
            var backoffSeconds: UInt64 = 1
            while !Task.isCancelled {
                guard let url = URL(string: "/api/v1/events", relativeTo: baseURL) else { return }
                var request = URLRequest(url: url)
                request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
                request.setValue("text/event-stream", forHTTPHeaderField: "Accept")
                request.timeoutInterval = 300

                do {
                    let (bytes, response) = try await URLSession.shared.bytes(for: request)
                    guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
                        try await Task.sleep(nanoseconds: backoffSeconds * 1_000_000_000)
                        backoffSeconds = min(backoffSeconds * 2, 30)
                        continue
                    }

                    backoffSeconds = 1
                    for try await line in bytes.lines {
                        if Task.isCancelled { break }
                        if line.hasPrefix("data:") {
                            await onEvent()
                        }
                    }
                } catch {
                    if Task.isCancelled { break }
                    try? await Task.sleep(nanoseconds: backoffSeconds * 1_000_000_000)
                    backoffSeconds = min(backoffSeconds * 2, 30)
                }
            }
        }
    }

    func stop() {
        task?.cancel()
        task = nil
    }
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
    var outboxCount: Int = 0

    var isSyncing: Bool = false
    var syncError: String?
    var lastSyncedAt: Date?
    var undoBannerMessage: String?

    var passkeys: [PasskeyInfo] = []
    var apiTokens: [APITokenInfo] = []
    var adminUsers: [AdminUser] = []
    var lastBackup: AdminBackupInfo?
    var serverVersion: String = "—"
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
    private let sseClient = SSEStreamClient()
    private var store: OfflineStore?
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

        keychain.set(normalizedURL, for: .serverURL)
        keychain.set(token, for: .apiToken)
        keychain.set(email, for: .userEmail)

        self.serverURL = normalizedURL
        self.userEmail = email
        self.currentUser = user
        configureSession(serverURL: normalizedURL, token: token)
        self.authState = .signedIn

        _ = await notifications.requestAuthorization()
        await syncNow()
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

        keychain.set(normalizedURL, for: .serverURL)
        keychain.set(finish.sessionToken, for: .apiToken)
        keychain.set(finish.user.email, for: .userEmail)

        self.serverURL = normalizedURL
        self.userEmail = finish.user.email
        self.currentUser = finish.user
        configureSession(serverURL: normalizedURL, token: finish.sessionToken)
        self.authState = .signedIn

        _ = await notifications.requestAuthorization()
        await syncNow()
    }

    func signOut() {
        let logoutURL = URL(string: serverURL)
        let logoutToken = keychain.get(.apiToken)
        Task {
            await sseClient.stop()
            if let logoutURL, let logoutToken, !logoutToken.isEmpty {
                _ = try? await rawRequest(baseURL: logoutURL, path: "/api/v1/auth/logout", method: "POST", body: nil, token: logoutToken)
            }
        }
        keychain.clearAll()
        syncEngine = nil
        apiClient = nil
        store = nil
        currentUser = nil
        projects = []
        sections = []
        tasks = []
        outboxCount = 0
        passkeys = []
        apiTokens = []
        adminUsers = []
        lastBackup = nil
        pendingProjectInvites = []
        authState = .signedOut
    }

    func syncNow() async {
        guard let syncEngine else { return }
        isSyncing = true
        syncError = nil
        defer { isSyncing = false }

        do {
            let state = try await syncEngine.syncNow()
            self.projects = state.projects
            self.sections = state.sections
            self.tasks = state.tasks
            self.outboxCount = state.outbox.count
            lastSyncedAt = Date()
            await reconcileNotifications()
            await refreshPendingProjectInvites()
        } catch {
            syncError = error.localizedDescription
        }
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

    func addTaskFromQuickAdd(_ input: String, defaultProjectID: String? = nil) async {
        let parsed = QuickAddParser.parse(input, projects: activeProjects, sections: sections)
        let trimmedTitle = parsed.title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedTitle.isEmpty else { return }

        let targetProjectID = parsed.projectID ?? defaultProjectID ?? inboxProject?.id ?? activeProjects.first?.id ?? "inbox"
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
            priority: parsed.priority ?? 4,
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

        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: "task.upsert",
            entityID: taskID,
            sortOrder: nextOrder,
            projectID: targetProjectID,
            sectionID: parsed.sectionID,
            title: trimmedTitle,
            priority: parsed.priority ?? 4,
            labels: parsed.labels,
            dueDate: parsed.dueDate,
            dueTime: parsed.dueTime,
            recurrence: parsed.recurrence
        )
        try? await syncEngine.enqueue(mut)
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
        let mut = SyncMutation(
            mutationID: UUID().uuidString.lowercased(),
            type: "task.upsert",
            entityID: task.id,
            sortOrder: task.sortOrder,
            projectID: task.projectID,
            sectionID: task.sectionID,
            title: task.title,
            description: task.description,
            priority: task.priority,
            labels: task.labels,
            dueDate: task.dueDate,
            dueTime: task.dueTime,
            clearDue: task.dueDate == nil,
            deadlineDate: task.deadlineDate,
            clearDeadline: task.deadlineDate == nil,
            recurrence: task.recurrence,
            clearRecurrence: task.recurrence == nil
        )
        try? await syncEngine.enqueue(mut)
        await reconcileNotifications()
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
            if !self.tasks.contains(where: { $0.id == task.id }) {
                self.tasks.append(task)
            }
            let restoreMut = SyncMutation(
                mutationID: UUID().uuidString.lowercased(),
                type: "task.upsert",
                entityID: task.id,
                sortOrder: task.sortOrder,
                projectID: task.projectID,
                sectionID: task.sectionID,
                title: task.title,
                description: task.description,
                priority: task.priority,
                labels: task.labels,
                dueDate: task.dueDate,
                dueTime: task.dueTime,
                deadlineDate: task.deadlineDate,
                recurrence: task.recurrence
            )
            try? await syncEngine.enqueue(restoreMut)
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

    func fetchTaskReminders(taskID: String) async -> [TaskReminderInfo] {
        guard let apiClient else { return [] }
        return (try? await apiClient.listTaskReminders(taskID: taskID)) ?? []
    }

    func addTaskReminder(taskID: String, remindAt: Date) async -> TaskReminderInfo? {
        guard let apiClient else { return nil }
        let iso = ISO8601DateFormatter().string(from: remindAt)
        return try? await apiClient.createTaskReminder(taskID: taskID, remindAt: iso)
    }

    func removeTaskReminder(id: String) async {
        guard let apiClient else { return }
        try? await apiClient.deleteReminder(id: id)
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
        await notifications.reconcile(
            tasks: localNotificationsEnabled ? activeTasks : [],
            dailyDigestEnabled: localNotificationsEnabled && dailyDigestEnabled,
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

    func restoreAccountData(_ data: Data) async throws {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else { return }
        _ = try await rawRequest(baseURL: baseURL, path: "/api/v1/account/restore", method: "POST", body: data, token: token)
        await syncNow()
    }

    func resyncLocalCache() async {
        await syncNow()
    }

    func clearAccount() async throws {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else { return }
        _ = try await rawRequest(baseURL: baseURL, path: "/api/v1/account", method: "DELETE", body: nil, token: token)
        signOut()
    }

    func fetchAdminOverview() async {
        guard currentUser?.role == .admin,
              let baseURL = URL(string: serverURL),
              let token = keychain.get(.apiToken) else { return }

        if let data = try? await rawRequest(baseURL: baseURL, path: "/api/v1/admin/users", method: "GET", body: nil, token: token),
           let decoded = try? JSONDecoder().decode([AdminUser].self, from: data) {
            adminUsers = decoded
        }
        if let data = try? await rawRequest(baseURL: baseURL, path: "/api/v1/admin/backups", method: "GET", body: nil, token: token),
           let decoded = try? JSONDecoder().decode([AdminBackupInfo].self, from: data) {
            lastBackup = decoded.first
        }
        struct VersionResponse: Decodable { let version: String }
        if let data = try? await rawRequest(baseURL: baseURL, path: "/api/v1/version", method: "GET", body: nil, token: token),
           let decoded = try? JSONDecoder().decode(VersionResponse.self, from: data) {
            serverVersion = decoded.version
        }
    }

    func createInvite(scope: String) async throws -> String {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else {
            throw URLError(.userAuthenticationRequired)
        }
        struct InviteResponse: Decodable {
            let token: String
            let url: String?
        }
        let body = try JSONSerialization.data(withJSONObject: ["scope": scope])
        let data = try await rawRequest(baseURL: baseURL, path: "/api/v1/admin/invites", method: "POST", body: body, token: token)
        let decoded = try JSONDecoder().decode(InviteResponse.self, from: data)
        return decoded.url ?? "\(serverURL)/?invite=\(decoded.token)"
    }

    func resetUserPassword(userID: String) async throws -> String {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else {
            throw URLError(.userAuthenticationRequired)
        }
        struct ResetResponse: Decodable {
            let token: String
        }
        let data = try await rawRequest(baseURL: baseURL, path: "/api/v1/admin/users/\(userID)/reset-password", method: "POST", body: Data("{}".utf8), token: token)
        let decoded = try JSONDecoder().decode(ResetResponse.self, from: data)
        return "\(serverURL)/?reset=\(decoded.token)"
    }

    func deleteUser(userID: String) async throws {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else { return }
        _ = try await rawRequest(baseURL: baseURL, path: "/api/v1/admin/users/\(userID)", method: "DELETE", body: nil, token: token)
        adminUsers.removeAll { $0.id == userID }
    }

    func createBackup() async throws {
        guard let baseURL = URL(string: serverURL), let token = keychain.get(.apiToken) else { return }
        let data = try await rawRequest(baseURL: baseURL, path: "/api/v1/admin/backups", method: "POST", body: Data("{}".utf8), token: token)
        if let decoded = try? JSONDecoder().decode(AdminBackupInfo.self, from: data) {
            lastBackup = decoded
        } else {
            await fetchAdminOverview()
        }
    }

    // MARK: - Private

    private func configureSession(serverURL: String, token: String) {
        guard let url = URL(string: serverURL) else { return }
        let client = FeitinAPIClient(baseURL: url, bearerToken: token)
        let storeURL = FileManager.default
            .urls(for: .applicationSupportDirectory, in: .userDomainMask)
            .first!
            .appendingPathComponent("feitin-state.json")
        let offlineStore = OfflineStore(fileURL: storeURL)
        self.apiClient = client
        self.store = offlineStore
        self.syncEngine = SyncEngine(api: client, store: offlineStore, initialState: LocalState(userID: currentUser?.id))

        Task {
            await reloadFromStore()
            await reconcileNotifications()
            await sseClient.start(baseURL: url, token: token) { [weak self] in
                await self?.syncNow()
            }
        }
    }

    private func reloadFromStore() async {
        guard let store else { return }
        guard let state = try? await store.load(forUserID: currentUser?.id) else { return }
        self.projects = state.projects
        self.sections = state.sections
        self.tasks = state.tasks
        self.outboxCount = state.outbox.count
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
