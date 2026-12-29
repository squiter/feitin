import Foundation

public struct PlannedNotification: Sendable, Equatable, Identifiable {
    public var id: String
    public var taskID: String?
    public var title: String
    public var body: String
    public var fireDate: Date
    public var isDailyDigest: Bool

    public init(
        id: String,
        taskID: String? = nil,
        title: String,
        body: String,
        fireDate: Date,
        isDailyDigest: Bool = false
    ) {
        self.id = id
        self.taskID = taskID
        self.title = title
        self.body = body
        self.fireDate = fireDate
        self.isDailyDigest = isDailyDigest
    }
}

/// The icon badge from `fireDate` on.
public struct PlannedBadge: Sendable, Equatable {
    public var fireDate: Date
    public var count: Int

    public init(fireDate: Date, count: Int) {
        self.fireDate = fireDate
        self.count = count
    }
}

public enum NotificationPlanner {
    /// Cap on task plus extra reminder alerts. With the digest and `badgeNights` it fills iOS's 64 pending requests.
    public static let maxScheduledTasks = 60

    /// Midnights scheduled ahead, so the badge stays right while the app is closed.
    public static let badgeNights = 3

    /// Reminders closer than this to the task's own due time are the same alert (server auto-reminder).
    private static let dedupeWindow: TimeInterval = 60

    /// Gregorian in the device time zone: due dates are ISO dates whatever calendar the device displays.
    public static var deviceCalendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = .current
        return calendar
    }

    public static func plan(
        tasks: [FeitinTask],
        reminders: [TaskReminderInfo] = [],
        now: Date = Date(),
        dailyDigestTime: (hour: Int, minute: Int)? = nil,
        calendar: Calendar = deviceCalendar
    ) -> [PlannedNotification] {
        var taskNotifications: [PlannedNotification] = []
        var activeTasks: [String: FeitinTask] = [:]
        var dueDates: [String: Date] = [:]

        for task in tasks where !task.isDeleted && !task.isCompleted {
            activeTasks[task.id] = task
            guard let fireDate = dueFireDate(of: task, calendar: calendar), fireDate > now else { continue }
            dueDates[task.id] = fireDate

            taskNotifications.append(
                PlannedNotification(
                    id: "task-\(task.id)",
                    taskID: task.id,
                    title: task.title.isEmpty ? "Tarefa sem título" : task.title,
                    body: "Horário: \(clockTime(fireDate, calendar: calendar))",
                    fireDate: fireDate
                )
            )
        }

        for reminder in reminders where reminder.sentAt == nil {
            guard let task = activeTasks[reminder.taskID],
                  let fireDate = parseRFC3339(reminder.remindAt),
                  fireDate > now else { continue }
            if let due = dueDates[task.id], abs(due.timeIntervalSince(fireDate)) < dedupeWindow { continue }

            taskNotifications.append(
                PlannedNotification(
                    id: "manual-\(reminder.id)",
                    taskID: task.id,
                    title: task.title.isEmpty ? "Lembrete" : task.title,
                    body: "Lembrete · \(clockTime(fireDate, calendar: calendar))",
                    fireDate: fireDate
                )
            )
        }

        taskNotifications.sort {
            if $0.fireDate != $1.fireDate {
                return $0.fireDate < $1.fireDate
            }
            return $0.id < $1.id
        }

        var result = Array(taskNotifications.prefix(maxScheduledTasks))

        if let digest = dailyDigestTime {
            var comps = calendar.dateComponents([.year, .month, .day], from: now)
            comps.hour = digest.hour
            comps.minute = digest.minute
            comps.second = 0
            if var fireDate = calendar.date(from: comps) {
                if fireDate <= now, let nextDay = calendar.date(byAdding: .day, value: 1, to: fireDate) {
                    fireDate = nextDay
                }
                if let body = digestBody(tasks: activeTasks.values, on: fireDate, calendar: calendar) {
                    result.append(
                        PlannedNotification(
                            id: "daily-digest",
                            taskID: nil,
                            title: "Resumo do dia · Feitin",
                            body: body,
                            fireDate: fireDate,
                            isDailyDigest: true
                        )
                    )
                }
            }
        }

        return result
    }

    /// Open tasks overdue or due on the day of `date`: the number on the app icon.
    public static func badgeCount(
        tasks: [FeitinTask],
        on date: Date = Date(),
        calendar: Calendar = deviceCalendar
    ) -> Int {
        dueCounts(
            tasks: tasks.lazy.filter { !$0.isDeleted && !$0.isCompleted },
            on: date,
            calendar: calendar
        ).total
    }

    /// The badge at the start of each of the next `badgeNights` days. Zero is kept: it clears the icon.
    public static func upcomingBadges(
        tasks: [FeitinTask],
        now: Date = Date(),
        calendar: Calendar = deviceCalendar
    ) -> [PlannedBadge] {
        let today = calendar.startOfDay(for: now)
        return (1...badgeNights).compactMap { offset in
            guard let day = calendar.date(byAdding: .day, value: offset, to: today) else { return nil }
            let midnight = calendar.startOfDay(for: day)
            return PlannedBadge(
                fireDate: midnight,
                count: badgeCount(tasks: tasks, on: midnight, calendar: calendar)
            )
        }
    }

    /// Parses server timestamps, with or without fractional seconds.
    public static func parseRFC3339(_ raw: String) -> Date? {
        let formatter = ISO8601DateFormatter()
        if let date = formatter.date(from: raw) { return date }
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return formatter.date(from: raw)
    }

    /// The reminders of `task` worth keeping on the device after a server refresh.
    ///
    /// The server list includes its automatic reminder at the task's due time, which the task itself
    /// already schedules; storing it would leave a stale alert behind after a reschedule. A reminder
    /// already in `cached` was not one of those, so it stays.
    public static func remindersToStore(
        fetched: [TaskReminderInfo],
        cached: [TaskReminderInfo],
        task: FeitinTask?,
        now: Date = Date(),
        calendar: Calendar = deviceCalendar
    ) -> [TaskReminderInfo] {
        let due = task.flatMap { dueFireDate(of: $0, calendar: calendar) }
        let cachedIDs = Set(cached.map(\.id))
        return fetched.filter { reminder in
            guard reminder.sentAt == nil,
                  let date = parseRFC3339(reminder.remindAt),
                  date > now else { return false }
            guard let due, !cachedIDs.contains(reminder.id) else { return true }
            return abs(due.timeIntervalSince(date)) >= dedupeWindow
        }
    }

    /// Drops tasks whose completion or deletion is still waiting in the outbox (e.g. done offline).
    public static func applyingPendingRemovals(
        to tasks: [FeitinTask],
        outbox: [SyncMutation]
    ) -> [FeitinTask] {
        var completed: Set<String> = []
        var deleted: Set<String> = []
        for mutation in outbox {
            switch mutation.type {
            case "task.complete": completed.insert(mutation.entityID)
            case "task.reopen": completed.remove(mutation.entityID)
            case "task.delete": deleted.insert(mutation.entityID)
            case "task.upsert", "task.restore": deleted.remove(mutation.entityID)
            default: break
            }
        }
        if completed.isEmpty && deleted.isEmpty { return tasks }
        return tasks.filter { !completed.contains($0.id) && !deleted.contains($0.id) }
    }

    private static func clockTime(_ date: Date, calendar: Calendar) -> String {
        let comps = calendar.dateComponents([.hour, .minute], from: date)
        return String(format: "%02d:%02d", comps.hour ?? 0, comps.minute ?? 0)
    }

    /// `total` includes `overdue`.
    private static func dueCounts(
        tasks: some Sequence<FeitinTask>,
        on date: Date,
        calendar: Calendar
    ) -> (total: Int, overdue: Int) {
        let day = ViewsFilter.todayISO(now: date, calendar: calendar)
        var total = 0
        var overdue = 0
        for task in tasks {
            guard let due = task.dueDate, due.count == 10, due <= day else { continue }
            total += 1
            if due < day { overdue += 1 }
        }
        return (total, overdue)
    }

    /// Nil when nothing is due on or before the digest day: there is then no digest to show.
    private static func digestBody(
        tasks: some Sequence<FeitinTask>,
        on date: Date,
        calendar: Calendar
    ) -> String? {
        let (total, overdue) = dueCounts(tasks: tasks, on: date, calendar: calendar)
        switch (total, overdue) {
        case (0, _): return nil
        case (1, 1): return "Você tem 1 tarefa atrasada para resolver hoje."
        case (1, _): return "Você tem 1 tarefa para hoje."
        case (_, 0): return "Você tem \(total) tarefas para hoje."
        default: return "Você tem \(total) tarefas para hoje (\(overdue) atrasadas)."
        }
    }

    private static func dueFireDate(of task: FeitinTask, calendar: Calendar) -> Date? {
        guard let date = task.dueDate, let time = task.dueTime else { return nil }
        let dateParts = date.split(separator: "-")
        let timeParts = time.split(separator: ":")
        guard dateParts.count == 3, timeParts.count == 2,
              let year = Int(dateParts[0]),
              let month = Int(dateParts[1]),
              let day = Int(dateParts[2]),
              let hour = Int(timeParts[0]),
              let minute = Int(timeParts[1]) else {
            return nil
        }

        var comps = DateComponents()
        comps.year = year
        comps.month = month
        comps.day = day
        comps.hour = hour
        comps.minute = minute
        comps.second = 0
        return calendar.date(from: comps)
    }
}
