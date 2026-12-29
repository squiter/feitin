import Foundation

public enum ProjectVisibility: String, Sendable, Codable, Equatable {
    case personal
    case shared
}

public enum UserRole: String, Sendable, Codable, Equatable {
    case admin
    case member
}

public enum UserScope: String, Sendable, Codable, Equatable {
    case household
    case isolated
}

public enum RecurrenceMode: String, Sendable, Codable, Equatable {
    case fixed
    case afterCompletion = "after_completion"
}

public enum RecurrenceUnit: String, Sendable, Codable, Equatable {
    case day
    case week
    case month
    case year
}

public struct RecurrenceRule: Sendable, Codable, Equatable {
    public var mode: RecurrenceMode
    public var unit: RecurrenceUnit
    public var interval: Int
    public var dayOfMonth: Int?
    public var weekdays: [Int]?

    enum CodingKeys: String, CodingKey {
        case mode
        case unit
        case interval
        case dayOfMonth = "day_of_month"
        case weekdays
    }

    public init(
        mode: RecurrenceMode,
        unit: RecurrenceUnit,
        interval: Int = 1,
        dayOfMonth: Int? = nil,
        weekdays: [Int]? = nil
    ) {
        self.mode = mode
        self.unit = unit
        self.interval = interval
        self.dayOfMonth = dayOfMonth
        self.weekdays = weekdays
    }
}

public struct Project: Sendable, Codable, Equatable, Identifiable {
    public var id: String
    public var ownerUserID: String
    public var name: String
    public var visibility: ProjectVisibility
    public var isInbox: Bool
    public var color: String
    public var sortOrder: Int
    public var createdAt: String
    public var updatedAt: String
    public var deletedAt: String?

    public var isDeleted: Bool { deletedAt != nil }

    enum CodingKeys: String, CodingKey {
        case id
        case ownerUserID = "owner_user_id"
        case name
        case visibility
        case isInbox = "is_inbox"
        case color
        case sortOrder = "sort_order"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
        case deletedAt = "deleted_at"
    }

    public init(
        id: String,
        ownerUserID: String,
        name: String,
        visibility: ProjectVisibility = .personal,
        isInbox: Bool = false,
        color: String = "#808080",
        sortOrder: Int = 0,
        createdAt: String,
        updatedAt: String,
        deletedAt: String? = nil
    ) {
        self.id = id
        self.ownerUserID = ownerUserID
        self.name = name
        self.visibility = visibility
        self.isInbox = isInbox
        self.color = color
        self.sortOrder = sortOrder
        self.createdAt = createdAt
        self.updatedAt = updatedAt
        self.deletedAt = deletedAt
    }
}

/// Alias avoiding collision with `SwiftUI.Section` in SwiftUI views.
public typealias FeitinSection = Section

public struct Section: Sendable, Codable, Equatable, Identifiable {
    public var id: String
    public var projectID: String
    public var name: String
    public var sortOrder: Int
    public var createdAt: String
    public var updatedAt: String
    public var deletedAt: String?

    public var isDeleted: Bool { deletedAt != nil }

    enum CodingKeys: String, CodingKey {
        case id
        case projectID = "project_id"
        case name
        case sortOrder = "sort_order"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
        case deletedAt = "deleted_at"
    }

    public init(
        id: String,
        projectID: String,
        name: String,
        sortOrder: Int = 0,
        createdAt: String,
        updatedAt: String,
        deletedAt: String? = nil
    ) {
        self.id = id
        self.projectID = projectID
        self.name = name
        self.sortOrder = sortOrder
        self.createdAt = createdAt
        self.updatedAt = updatedAt
        self.deletedAt = deletedAt
    }
}

public struct FeitinTask: Sendable, Codable, Equatable, Identifiable {
    public var id: String
    public var projectID: String
    public var sectionID: String?
    public var createdByUserID: String
    public var title: String
    public var description: String?
    public var priority: Int?
    public var labels: [String]?
    public var dueDate: String?
    public var dueTime: String?
    public var deadlineDate: String?
    public var recurrence: RecurrenceRule?
    public var completedAt: String?
    public var sortOrder: Int
    public var createdAt: String
    public var updatedAt: String
    public var deletedAt: String?
    /// Short human code such as "FED-01". Assigned by the server only; nil until the first pull.
    public var code: String?

    enum CodingKeys: String, CodingKey {
        case id
        case projectID = "project_id"
        case sectionID = "section_id"
        case createdByUserID = "created_by_user_id"
        case title
        case code
        case description
        case priority
        case labels
        case dueDate = "due_date"
        case dueTime = "due_time"
        case deadlineDate = "deadline_date"
        case recurrence
        case completedAt = "completed_at"
        case sortOrder = "sort_order"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
        case deletedAt = "deleted_at"
    }

    public var effectivePriority: Int {
        priority ?? 4
    }

    public var isCompleted: Bool {
        completedAt != nil
    }

    public var isDeleted: Bool {
        deletedAt != nil
    }

    public init(
        id: String,
        projectID: String,
        sectionID: String? = nil,
        createdByUserID: String,
        title: String,
        description: String? = nil,
        priority: Int? = 4,
        labels: [String]? = nil,
        dueDate: String? = nil,
        dueTime: String? = nil,
        deadlineDate: String? = nil,
        recurrence: RecurrenceRule? = nil,
        completedAt: String? = nil,
        sortOrder: Int = 0,
        createdAt: String,
        updatedAt: String,
        deletedAt: String? = nil,
        code: String? = nil
    ) {
        self.code = code
        self.id = id
        self.projectID = projectID
        self.sectionID = sectionID
        self.createdByUserID = createdByUserID
        self.title = title
        self.description = description
        self.priority = priority
        self.labels = labels
        self.dueDate = dueDate
        self.dueTime = dueTime
        self.deadlineDate = deadlineDate
        self.recurrence = recurrence
        self.completedAt = completedAt
        self.sortOrder = sortOrder
        self.createdAt = createdAt
        self.updatedAt = updatedAt
        self.deletedAt = deletedAt
    }
}

public struct TaskComment: Sendable, Codable, Equatable, Identifiable {
    /// Server limit, in Unicode scalars, after trimming.
    public static let maxBodyLength = 4000

    public var id: String
    public var taskID: String
    public var authorUserID: String?
    /// Empty for a comment that has not come back from the server yet.
    public var authorName: String
    public var body: String
    public var createdAt: String
    public var updatedAt: String
    public var deletedAt: String?

    enum CodingKeys: String, CodingKey {
        case id
        case taskID = "task_id"
        case authorUserID = "author_user_id"
        case authorName = "author_name"
        case body
        case createdAt = "created_at"
        case updatedAt = "updated_at"
        case deletedAt = "deleted_at"
    }

    public init(
        id: String,
        taskID: String,
        authorUserID: String? = nil,
        authorName: String = "",
        body: String,
        createdAt: String,
        updatedAt: String,
        deletedAt: String? = nil
    ) {
        self.id = id
        self.taskID = taskID
        self.authorUserID = authorUserID
        self.authorName = authorName
        self.body = body
        self.createdAt = createdAt
        self.updatedAt = updatedAt
        self.deletedAt = deletedAt
    }

    public var isEdited: Bool {
        updatedAt != createdAt
    }

    /// The text to send, or nil when the server would refuse it.
    public static func normalizedBody(_ raw: String) -> String? {
        let body = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        return body.isEmpty || body.unicodeScalars.count > maxBodyLength ? nil : body
    }

    public static func oldestFirst(_ lhs: TaskComment, _ rhs: TaskComment) -> Bool {
        (lhs.createdAt, lhs.id) < (rhs.createdAt, rhs.id)
    }
}

public struct User: Sendable, Codable, Equatable, Identifiable {
    public var id: String
    public var email: String
    public var displayName: String
    public var role: UserRole
    public var scope: UserScope?
    public var createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case email
        case displayName = "display_name"
        case role
        case scope
        case createdAt = "created_at"
    }

    public init(
        id: String,
        email: String,
        displayName: String,
        role: UserRole = .member,
        scope: UserScope? = nil,
        createdAt: String
    ) {
        self.id = id
        self.email = email
        self.displayName = displayName
        self.role = role
        self.scope = scope
        self.createdAt = createdAt
    }
}

public struct SyncMutation: Sendable, Codable, Equatable {
    public var mutationID: String
    public var type: String
    public var entityID: String
    public var name: String?
    public var visibility: ProjectVisibility?
    public var color: String?
    public var sortOrder: Int?
    public var projectID: String?
    public var sectionID: String?
    public var clearSection: Bool?
    public var title: String?
    public var description: String?
    public var priority: Int?
    public var labels: [String]?
    public var dueDate: String?
    public var dueTime: String?
    public var clearDue: Bool?
    public var deadlineDate: String?
    public var clearDeadline: Bool?
    public var recurrence: RecurrenceRule?
    public var clearRecurrence: Bool?
    public var taskID: String?
    public var body: String?
    /// When the change was made on this device. Persisted with the outbox, never sent.
    public var clientTimestamp: String?
    /// The task a "task.restore" brings back, shown until the server returns it. Never sent.
    public var restoredTask: FeitinTask?

    enum CodingKeys: String, CodingKey {
        case restoredTask = "restored_task"
        case taskID = "task_id"
        case body
        case clientTimestamp = "client_timestamp"
        case mutationID = "mutation_id"
        case type
        case entityID = "entity_id"
        case name
        case visibility
        case color
        case sortOrder = "sort_order"
        case projectID = "project_id"
        case sectionID = "section_id"
        case clearSection = "clear_section"
        case title
        case description
        case priority
        case labels
        case dueDate = "due_date"
        case dueTime = "due_time"
        case clearDue = "clear_due"
        case deadlineDate = "deadline_date"
        case clearDeadline = "clear_deadline"
        case recurrence
        case clearRecurrence = "clear_recurrence"
    }

    public init(
        mutationID: String,
        type: String,
        entityID: String,
        name: String? = nil,
        visibility: ProjectVisibility? = nil,
        color: String? = nil,
        sortOrder: Int? = nil,
        projectID: String? = nil,
        sectionID: String? = nil,
        clearSection: Bool? = nil,
        title: String? = nil,
        description: String? = nil,
        priority: Int? = nil,
        labels: [String]? = nil,
        dueDate: String? = nil,
        dueTime: String? = nil,
        clearDue: Bool? = nil,
        deadlineDate: String? = nil,
        clearDeadline: Bool? = nil,
        recurrence: RecurrenceRule? = nil,
        clearRecurrence: Bool? = nil,
        taskID: String? = nil,
        body: String? = nil,
        clientTimestamp: String? = nil,
        restoredTask: FeitinTask? = nil
    ) {
        self.restoredTask = restoredTask
        self.taskID = taskID
        self.body = body
        self.clientTimestamp = clientTimestamp
        self.mutationID = mutationID
        self.type = type
        self.entityID = entityID
        self.name = name
        self.visibility = visibility
        self.color = color
        self.sortOrder = sortOrder
        self.projectID = projectID
        self.sectionID = sectionID
        self.clearSection = clearSection
        self.title = title
        self.description = description
        self.priority = priority
        self.labels = labels
        self.dueDate = dueDate
        self.dueTime = dueTime
        self.clearDue = clearDue
        self.deadlineDate = deadlineDate
        self.clearDeadline = clearDeadline
        self.recurrence = recurrence
        self.clearRecurrence = clearRecurrence
    }
}

public struct SyncPullResponse: Sendable, Codable, Equatable {
    public var cursor: Int64
    public var projects: [Project]
    public var sections: [Section]
    public var tasks: [FeitinTask]
    public var revokedProjectIDs: [String]?
    /// Nil when the server predates comments.
    public var comments: [TaskComment]?

    enum CodingKeys: String, CodingKey {
        case cursor
        case projects
        case sections
        case tasks
        case comments
        case revokedProjectIDs = "revoked_project_ids"
    }

    public init(
        cursor: Int64,
        projects: [Project] = [],
        sections: [Section] = [],
        tasks: [FeitinTask] = [],
        revokedProjectIDs: [String]? = nil,
        comments: [TaskComment]? = nil
    ) {
        self.comments = comments
        self.cursor = cursor
        self.projects = projects
        self.sections = sections
        self.tasks = tasks
        self.revokedProjectIDs = revokedProjectIDs
    }
}

public struct LocalState: Sendable, Codable, Equatable {
    public var userID: String?
    public var cursor: Int64
    public var projects: [Project]
    public var sections: [Section]
    public var tasks: [FeitinTask]
    public var outbox: [SyncMutation]
    /// Nil until a server response has delivered comments; syncs pull everything meanwhile.
    public var comments: [TaskComment]?

    enum CodingKeys: String, CodingKey {
        case userID = "user_id"
        case cursor
        case projects
        case sections
        case tasks
        case comments
        case outbox
    }

    public init(
        userID: String? = nil,
        cursor: Int64 = 0,
        projects: [Project] = [],
        sections: [Section] = [],
        tasks: [FeitinTask] = [],
        outbox: [SyncMutation] = [],
        comments: [TaskComment]? = nil
    ) {
        self.comments = comments
        self.userID = userID
        self.cursor = cursor
        self.projects = projects
        self.sections = sections
        self.tasks = tasks
        self.outbox = outbox
    }
}

public struct APITokenInfo: Sendable, Codable, Equatable, Identifiable {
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

public struct PasskeyInfo: Sendable, Codable, Equatable, Identifiable {
    public let id: String
    public let name: String
    public let createdAt: String
    public let lastUsedAt: String?

    enum CodingKeys: String, CodingKey {
        case id
        case name
        case createdAt = "created_at"
        case lastUsedAt = "last_used_at"
    }

    public init(id: String, name: String, createdAt: String, lastUsedAt: String? = nil) {
        self.id = id
        self.name = name
        self.createdAt = createdAt
        self.lastUsedAt = lastUsedAt
    }
}

public struct BackupFileInfo: Sendable, Codable, Equatable, Identifiable {
    public var id: String { filename }
    public let filename: String
    public let sizeBytes: Int64
    public let createdAt: String

    enum CodingKeys: String, CodingKey {
        case filename
        case sizeBytes = "size_bytes"
        case createdAt = "created_at"
    }

    public init(filename: String, sizeBytes: Int64, createdAt: String) {
        self.filename = filename
        self.sizeBytes = sizeBytes
        self.createdAt = createdAt
    }
}

public struct InviteResponse: Sendable, Codable, Equatable, Identifiable {
    public let id: String
    public let token: String
    public let scope: String
    public let expiresAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case token
        case scope
        case expiresAt = "expires_at"
    }

    public init(id: String, token: String, scope: String, expiresAt: String) {
        self.id = id
        self.token = token
        self.scope = scope
        self.expiresAt = expiresAt
    }
}

public struct PasswordResetResponse: Sendable, Codable, Equatable, Identifiable {
    public let id: String
    public let token: String
    public let expiresAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case token
        case expiresAt = "expires_at"
    }

    public init(id: String, token: String, expiresAt: String) {
        self.id = id
        self.token = token
        self.expiresAt = expiresAt
    }
}

public struct AdminVersionInfo: Sendable, Codable, Equatable, Identifiable {
    public var id: String { current }
    public let current: String
    public let latest: String
    public let updateAvailable: Bool
    public let releaseURL: String

    enum CodingKeys: String, CodingKey {
        case current
        case latest
        case updateAvailable = "update_available"
        case releaseURL = "release_url"
    }

    public init(current: String, latest: String, updateAvailable: Bool, releaseURL: String) {
        self.current = current
        self.latest = latest
        self.updateAvailable = updateAvailable
        self.releaseURL = releaseURL
    }
}

/// Response of `POST /api/v1/account/import`; existing items are skipped.
public struct AccountImportSummary: Sendable, Codable, Equatable {
    public let importedProjects: Int
    public let importedSections: Int
    public let importedTasks: Int
    public let skippedProjects: Int
    public let skippedSections: Int
    public let skippedTasks: Int

    enum CodingKeys: String, CodingKey {
        case importedProjects = "imported_projects"
        case importedSections = "imported_sections"
        case importedTasks = "imported_tasks"
        case skippedProjects = "skipped_projects"
        case skippedSections = "skipped_sections"
        case skippedTasks = "skipped_tasks"
    }

    public var message: String {
        let restored = "Restaurado: \(importedProjects) lista(s), \(importedTasks) tarefa(s)."
        guard skippedProjects + skippedTasks > 0 else { return restored }
        return restored + " Já existiam: \(skippedProjects) lista(s), \(skippedTasks) tarefa(s)."
    }
}

/// Response of `POST /api/v1/account/clear-data`; the account itself is kept.
public struct AccountClearSummary: Sendable, Codable, Equatable {
    public let deletedProjects: Int
    public let deletedSections: Int
    public let deletedTasks: Int

    enum CodingKeys: String, CodingKey {
        case deletedProjects = "deleted_projects"
        case deletedSections = "deleted_sections"
        case deletedTasks = "deleted_tasks"
    }

    public var message: String {
        "Conta limpa: \(deletedTasks) tarefa(s) e \(deletedProjects) lista(s) removidas."
    }

    /// Whether the typed text confirms the clear.
    public static func isConfirmation(_ text: String) -> Bool {
        text.trimmingCharacters(in: .whitespacesAndNewlines).caseInsensitiveCompare("LIMPAR") == .orderedSame
    }
}

/// The chosen reminder time has already passed.
public struct ReminderTimeInPastError: Error {
    public init() {}
}

public struct TaskReminderInfo: Sendable, Codable, Equatable, Identifiable {
    public var id: String
    public var taskID: String
    public var remindAt: String
    public var sentAt: String?

    enum CodingKeys: String, CodingKey {
        case id
        case taskID = "task_id"
        case remindAt = "remind_at"
        case sentAt = "sent_at"
    }

    public init(id: String, taskID: String, remindAt: String, sentAt: String? = nil) {
        self.id = id
        self.taskID = taskID
        self.remindAt = remindAt
        self.sentAt = sentAt
    }
}

public struct ProjectShareOwner: Sendable, Codable, Equatable {
    public let userID: String
    public let email: String
    public let displayName: String?

    enum CodingKeys: String, CodingKey {
        case userID = "user_id"
        case email
        case displayName = "display_name"
    }

    public init(userID: String, email: String, displayName: String? = nil) {
        self.userID = userID
        self.email = email
        self.displayName = displayName
    }
}

public struct ProjectShareMember: Sendable, Codable, Equatable, Identifiable {
    public var id: String { userID }
    public let userID: String
    public let email: String
    public let displayName: String?
    public let role: String
    public let createdAt: String

    enum CodingKeys: String, CodingKey {
        case userID = "user_id"
        case email
        case displayName = "display_name"
        case role
        case createdAt = "created_at"
    }

    public init(userID: String, email: String, displayName: String? = nil, role: String, createdAt: String) {
        self.userID = userID
        self.email = email
        self.displayName = displayName
        self.role = role
        self.createdAt = createdAt
    }
}

public struct ProjectShareInvite: Sendable, Codable, Equatable, Identifiable {
    public let id: String
    public let inviteeEmail: String
    public let status: String
    public let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case inviteeEmail = "invitee_email"
        case status
        case createdAt = "created_at"
    }

    public init(id: String, inviteeEmail: String, status: String, createdAt: String) {
        self.id = id
        self.inviteeEmail = inviteeEmail
        self.status = status
        self.createdAt = createdAt
    }
}

public struct ProjectSharesResponse: Sendable, Codable, Equatable {
    public let owner: ProjectShareOwner
    public let members: [ProjectShareMember]
    public let pendingInvites: [ProjectShareInvite]

    enum CodingKeys: String, CodingKey {
        case owner
        case members
        case pendingInvites = "pending_invites"
    }

    public init(owner: ProjectShareOwner, members: [ProjectShareMember], pendingInvites: [ProjectShareInvite]) {
        self.owner = owner
        self.members = members
        self.pendingInvites = pendingInvites
    }
}

public struct ShareProjectResult: Sendable, Codable, Equatable {
    public let kind: String
    public let invite: ProjectShareInvite?
    public let inviteURL: String?
    public let token: String?
    public let expiresAt: String?
    public let remainingQuota: Int?

    enum CodingKeys: String, CodingKey {
        case kind
        case invite
        case inviteURL = "invite_url"
        case token
        case expiresAt = "expires_at"
        case remainingQuota = "remaining_quota"
    }

    public init(
        kind: String,
        invite: ProjectShareInvite? = nil,
        inviteURL: String? = nil,
        token: String? = nil,
        expiresAt: String? = nil,
        remainingQuota: Int? = nil
    ) {
        self.kind = kind
        self.invite = invite
        self.inviteURL = inviteURL
        self.token = token
        self.expiresAt = expiresAt
        self.remainingQuota = remainingQuota
    }
}

public struct PendingProjectInvite: Sendable, Codable, Equatable, Identifiable {
    public let id: String
    public let projectID: String
    public let projectName: String
    public let projectColor: String
    public let invitedByName: String?
    public let invitedByEmail: String
    public let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case projectID = "project_id"
        case projectName = "project_name"
        case projectColor = "project_color"
        case invitedByName = "invited_by_name"
        case invitedByEmail = "invited_by_email"
        case createdAt = "created_at"
    }

    public init(
        id: String,
        projectID: String,
        projectName: String,
        projectColor: String,
        invitedByName: String? = nil,
        invitedByEmail: String,
        createdAt: String
    ) {
        self.id = id
        self.projectID = projectID
        self.projectName = projectName
        self.projectColor = projectColor
        self.invitedByName = invitedByName
        self.invitedByEmail = invitedByEmail
        self.createdAt = createdAt
    }
}

public struct PendingProjectInvitesResponse: Sendable, Codable, Equatable {
    public let invites: [PendingProjectInvite]

    public init(invites: [PendingProjectInvite]) {
        self.invites = invites
    }
}

public struct AcceptProjectInviteResponse: Sendable, Codable, Equatable {
    public let projectID: String

    enum CodingKeys: String, CodingKey {
        case projectID = "project_id"
    }

    public init(projectID: String) {
        self.projectID = projectID
    }
}
