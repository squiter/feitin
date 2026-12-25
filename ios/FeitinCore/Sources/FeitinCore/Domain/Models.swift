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

    enum CodingKeys: String, CodingKey {
        case id
        case projectID = "project_id"
        case sectionID = "section_id"
        case createdByUserID = "created_by_user_id"
        case title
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
        deletedAt: String? = nil
    ) {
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

    enum CodingKeys: String, CodingKey {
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
        clearRecurrence: Bool? = nil
    ) {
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

    enum CodingKeys: String, CodingKey {
        case cursor
        case projects
        case sections
        case tasks
        case revokedProjectIDs = "revoked_project_ids"
    }

    public init(
        cursor: Int64,
        projects: [Project] = [],
        sections: [Section] = [],
        tasks: [FeitinTask] = [],
        revokedProjectIDs: [String]? = nil
    ) {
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

    enum CodingKeys: String, CodingKey {
        case userID = "user_id"
        case cursor
        case projects
        case sections
        case tasks
        case outbox
    }

    public init(
        userID: String? = nil,
        cursor: Int64 = 0,
        projects: [Project] = [],
        sections: [Section] = [],
        tasks: [FeitinTask] = [],
        outbox: [SyncMutation] = []
    ) {
        self.userID = userID
        self.cursor = cursor
        self.projects = projects
        self.sections = sections
        self.tasks = tasks
        self.outbox = outbox
    }
}
