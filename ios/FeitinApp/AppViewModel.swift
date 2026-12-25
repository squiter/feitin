import Foundation
import Observation
import SwiftUI
import FeitinCore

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

    var preferredTheme: String = "system" {
        didSet {
            UserDefaults.standard.set(preferredTheme, forKey: "feitin.preferredTheme")
        }
    }

    private let keychain = KeychainStore.shared
    private let notifications = LocalNotificationManager.shared
    private var store: OfflineStore?
    private var apiClient: FeitinAPIClient?
    private var syncEngine: SyncEngine?

    init() {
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
        let session = try await client.login(email: email, password: password)

        keychain.set(normalizedURL, for: .serverURL)
        keychain.set(session.token, for: .apiToken)
        keychain.set(email, for: .userEmail)

        self.serverURL = normalizedURL
        self.userEmail = email
        self.currentUser = session.user
        configureSession(serverURL: normalizedURL, token: session.token)
        self.authState = .signedIn

        _ = await notifications.requestAuthorization()
        await syncNow()
    }

    func signOut() {
        keychain.clearAll()
        syncEngine = nil
        apiClient = nil
        store = nil
        currentUser = nil
        projects = []
        sections = []
        tasks = []
        outboxCount = 0
        authState = .signedOut
    }

    func syncNow() async {
        guard let syncEngine else { return }
        isSyncing = true
        syncError = nil
        defer { isSyncing = false }

        do {
            try await syncEngine.sync()
            await reloadFromStore()
            lastSyncedAt = Date()
            await reconcileNotifications()
        } catch {
            syncError = error.localizedDescription
        }
    }

    func addTaskFromQuickAdd(_ input: String, defaultProjectID: String? = nil) async {
        let parsed = QuickAddParser.parse(input)
        let trimmedTitle = parsed.title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedTitle.isEmpty else { return }

        let targetProjectID = defaultProjectID ?? inboxProject?.id ?? activeProjects.first?.id ?? "inbox"
        let now = ISO8601DateFormatter().string(from: Date())
        let task = FeitinTask(
            id: UUID().uuidString.lowercased(),
            projectId: targetProjectID,
            sectionId: nil,
            createdByUserId: currentUser?.id ?? "local",
            title: trimmedTitle,
            description: nil,
            priority: parsed.priority ?? 4,
            labels: parsed.labels,
            dueDate: parsed.dueDate,
            dueTime: parsed.dueTime,
            deadlineDate: parsed.deadlineDate,
            recurrence: parsed.recurrence,
            completedAt: nil,
            sortOrder: (tasks.map(\.sortOrder).max() ?? 0) + 1,
            createdAt: now,
            updatedAt: now,
            deletedAt: nil
        )

        guard let syncEngine else {
            tasks.append(task)
            await reconcileNotifications()
            return
        }

        await syncEngine.enqueueCreateTask(task)
        await reloadFromStore()
        await reconcileNotifications()
        await syncNow()
    }

    func toggleComplete(_ task: FeitinTask) async {
        guard let syncEngine else { return }
        await syncEngine.enqueueToggleComplete(task: task)
        await reloadFromStore()
        await reconcileNotifications()
        await syncNow()
    }

    func updateTask(_ task: FeitinTask) async {
        guard let syncEngine else { return }
        await syncEngine.enqueueUpdateTask(task)
        await reloadFromStore()
        await reconcileNotifications()
        await syncNow()
    }

    func deleteTask(_ task: FeitinTask) async {
        guard let syncEngine else { return }
        await syncEngine.enqueueDeleteTask(id: task.id)
        await reloadFromStore()
        await reconcileNotifications()
        await syncNow()
    }

    func reconcileNotifications() async {
        await notifications.reconcile(
            tasks: activeTasks,
            dailyDigestEnabled: dailyDigestEnabled,
            dailyDigestTime: dailyDigestTime
        )
    }

    private func configureSession(serverURL: String, token: String) {
        guard let url = URL(string: serverURL) else { return }
        let client = FeitinAPIClient(baseURL: url, token: token)
        let storeURL = FileManager.default
            .urls(for: .applicationSupportDirectory, in: .userDomainMask)
            .first!
            .appendingPathComponent("feitin-state.json")
        let offlineStore = OfflineStore(fileURL: storeURL)
        self.apiClient = client
        self.store = offlineStore
        self.syncEngine = SyncEngine(apiClient: client, store: offlineStore)

        Task {
            await reloadFromStore()
            await reconcileNotifications()
        }
    }

    private func reloadFromStore() async {
        guard let store else { return }
        let state = await store.load()
        self.projects = state.projects
        self.sections = state.sections
        self.tasks = state.tasks
        self.outboxCount = state.outbox.count
    }

    private func normalizeServerURL(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.hasPrefix("http://") || trimmed.hasPrefix("https://") {
            return trimmed.hasSuffix("/") ? String(trimmed.dropLast()) : trimmed
        }
        return "https://\(trimmed)"
    }
}
