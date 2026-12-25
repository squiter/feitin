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

public enum NotificationPlanner {
    public static let maxScheduledTasks = 60

    public static func plan(
        tasks: [FeitinTask],
        now: Date = Date(),
        dailyDigestTime: (hour: Int, minute: Int)? = nil,
        calendar: Calendar = .current
    ) -> [PlannedNotification] {
        var taskNotifications: [PlannedNotification] = []

        for task in tasks where !task.isDeleted && !task.isCompleted {
            guard let dueDate = task.dueDate, let dueTime = task.dueTime else { continue }
            guard let fireDate = parseFireDate(date: dueDate, time: dueTime, calendar: calendar) else { continue }
            guard fireDate > now else { continue }

            taskNotifications.append(
                PlannedNotification(
                    id: "task-\(task.id)",
                    taskID: task.id,
                    title: task.title,
                    body: "Due at \(dueTime)",
                    fireDate: fireDate,
                    isDailyDigest: false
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
                result.append(
                    PlannedNotification(
                        id: "daily-digest",
                        taskID: nil,
                        title: "Feitin Daily Digest",
                        body: "Review your tasks for today",
                        fireDate: fireDate,
                        isDailyDigest: true
                    )
                )
            }
        }

        return result
    }

    private static func parseFireDate(date: String, time: String, calendar: Calendar) -> Date? {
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
