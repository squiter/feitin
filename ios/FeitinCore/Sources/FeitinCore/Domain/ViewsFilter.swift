import Foundation

public struct TodayViewData: Sendable, Equatable {
    public var overdue: [FeitinTask]
    public var dueToday: [FeitinTask]
    public var completedToday: [FeitinTask]

    public init(
        overdue: [FeitinTask] = [],
        dueToday: [FeitinTask] = [],
        completedToday: [FeitinTask] = []
    ) {
        self.overdue = overdue
        self.dueToday = dueToday
        self.completedToday = completedToday
    }
}

public struct UpcomingDateGroup: Sendable, Equatable {
    public var date: String
    public var tasks: [FeitinTask]

    public init(date: String, tasks: [FeitinTask]) {
        self.date = date
        self.tasks = tasks
    }
}

public struct ProjectSectionGroup: Sendable, Equatable {
    public var section: Section?
    public var tasks: [FeitinTask]

    public init(section: Section?, tasks: [FeitinTask]) {
        self.section = section
        self.tasks = tasks
    }
}

public enum ViewsFilter {
    public static func today(
        tasks: [FeitinTask],
        todayDateString: String
    ) -> TodayViewData {
        let active = tasks.filter { !$0.isDeleted }

        let overdue = active
            .filter { !$0.isCompleted && ($0.dueDate ?? "") < todayDateString && $0.dueDate != nil }
            .sorted(by: taskSort)

        let dueToday = active
            .filter { !$0.isCompleted && $0.dueDate == todayDateString }
            .sorted(by: taskSort)

        let completedToday = active
            .filter { task in
                guard let completedAt = task.completedAt else { return false }
                return completedAt.hasPrefix(todayDateString)
            }
            .sorted { ($0.completedAt ?? "") > ($1.completedAt ?? "") }

        return TodayViewData(
            overdue: overdue,
            dueToday: dueToday,
            completedToday: completedToday
        )
    }

    public static func inbox(
        tasks: [FeitinTask],
        projects: [Project]
    ) -> [FeitinTask] {
        guard let inboxProject = projects.first(where: { !$0.isDeleted && $0.isInbox }) else {
            return []
        }
        return tasks
            .filter { !$0.isDeleted && !$0.isCompleted && $0.projectID == inboxProject.id }
            .sorted(by: taskSort)
    }

    public static func upcoming(
        tasks: [FeitinTask],
        fromDateString: String
    ) -> [UpcomingDateGroup] {
        let upcomingTasks = tasks.filter { task in
            guard !task.isDeleted, !task.isCompleted, let due = task.dueDate else { return false }
            return due >= fromDateString
        }

        let grouped = Dictionary(grouping: upcomingTasks, by: { $0.dueDate ?? "" })
        return grouped.keys.sorted().map { date in
            UpcomingDateGroup(
                date: date,
                tasks: (grouped[date] ?? []).sorted(by: taskSort)
            )
        }
    }

    public static func project(
        projectID: String,
        tasks: [FeitinTask],
        sections: [Section]
    ) -> [ProjectSectionGroup] {
        let projectTasks = tasks.filter { !$0.isDeleted && !$0.isCompleted && $0.projectID == projectID }
        let projectSections = sections
            .filter { !$0.isDeleted && $0.projectID == projectID }
            .sorted { $0.sortOrder < $1.sortOrder }

        var groups: [ProjectSectionGroup] = []

        let unsectioned = projectTasks
            .filter { $0.sectionID == nil }
            .sorted(by: taskSort)
        if !unsectioned.isEmpty || projectSections.isEmpty {
            groups.append(ProjectSectionGroup(section: nil, tasks: unsectioned))
        }

        for section in projectSections {
            let sectionTasks = projectTasks
                .filter { $0.sectionID == section.id }
                .sorted(by: taskSort)
            groups.append(ProjectSectionGroup(section: section, tasks: sectionTasks))
        }

        return groups
    }

    private static func taskSort(_ lhs: FeitinTask, _ rhs: FeitinTask) -> Bool {
        if lhs.effectivePriority != rhs.effectivePriority {
            return lhs.effectivePriority < rhs.effectivePriority
        }
        if (lhs.dueDate ?? "9999-99-99") != (rhs.dueDate ?? "9999-99-99") {
            return (lhs.dueDate ?? "9999-99-99") < (rhs.dueDate ?? "9999-99-99")
        }
        if (lhs.dueTime ?? "99:99") != (rhs.dueTime ?? "99:99") {
            return (lhs.dueTime ?? "99:99") < (rhs.dueTime ?? "99:99")
        }
        return lhs.sortOrder < rhs.sortOrder
    }

    public static func todayISO(now: Date = Date(), calendar: Calendar = .current) -> String {
        let comps = calendar.dateComponents([.year, .month, .day], from: now)
        return String(format: "%04d-%02d-%02d", comps.year ?? 1970, comps.month ?? 1, comps.day ?? 1)
    }

    public static func formatDateDMY(_ isoDate: String) -> String {
        let parts = isoDate.split(separator: "-")
        guard parts.count == 3 else { return isoDate }
        return "\(parts[2])-\(parts[1])-\(parts[0])"
    }

    public static func diffDaysISO(_ targetISO: String, from baseISO: String) -> Int? {
        let tParts = targetISO.split(separator: "-").compactMap { Int($0) }
        let bParts = baseISO.split(separator: "-").compactMap { Int($0) }
        guard tParts.count == 3, bParts.count == 3 else { return nil }
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(secondsFromGMT: 0)!
        guard
            let tDate = cal.date(from: DateComponents(year: tParts[0], month: tParts[1], day: tParts[2])),
            let bDate = cal.date(from: DateComponents(year: bParts[0], month: bParts[1], day: bParts[2]))
        else { return nil }
        return cal.dateComponents([.day], from: bDate, to: tDate).day
    }

    public static func formatDueLabel(
        dueDate: String?,
        dueTime: String? = nil,
        today: String = ViewsFilter.todayISO()
    ) -> String {
        guard let dueDate, !dueDate.isEmpty else { return "" }
        let diff = diffDaysISO(dueDate, from: today)

        let dayPart: String
        switch diff {
        case 0:
            dayPart = "Hoje"
        case 1:
            dayPart = "Amanhã"
        case -1:
            dayPart = "Ontem"
        case let d? where d >= 2 && d <= 6:
            dayPart = "Em \(d) dias"
        case let d? where d <= -2 && d >= -6:
            dayPart = "Há \(abs(d)) dias"
        default:
            dayPart = formatDateDMY(dueDate)
        }

        if let dueTime, !dueTime.isEmpty {
            return "\(dayPart), \(dueTime)"
        }
        return dayPart
    }
}
