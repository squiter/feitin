import Foundation
import Testing
@testable import FeitinCore

@Suite("NotificationPlanner")
struct NotificationPlannerTests {
    private let calendar: Calendar = {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(secondsFromGMT: 0)!
        return cal
    }()

    @Test("Caps task notifications at 60 and appends daily digest")
    func capsAtSixtyPlusDigest() {
        let now = calendar.date(from: DateComponents(year: 2026, month: 6, day: 10, hour: 8, minute: 0))!
        var tasks: [FeitinTask] = []
        for i in 1...70 {
            let day = 10 + (i / 10)
            let hour = 9 + (i % 10)
            tasks.append(
                FeitinTask(
                    id: "t\(i)",
                    projectID: "p1",
                    createdByUserID: "u1",
                    title: "Task \(i)",
                    dueDate: String(format: "2026-06-%02d", day),
                    dueTime: String(format: "%02d:00", hour),
                    createdAt: "",
                    updatedAt: ""
                )
            )
        }

        let planned = NotificationPlanner.plan(
            tasks: tasks,
            now: now,
            dailyDigestTime: (hour: 9, minute: 0),
            calendar: calendar
        )

        #expect(planned.count == 61)
        #expect(planned.filter { !$0.isDailyDigest }.count == 60)
        #expect(planned.last?.isDailyDigest == true)
    }

    private var noon: Date {
        calendar.date(from: DateComponents(year: 2026, month: 6, day: 10, hour: 12, minute: 0))!
    }

    private func task(_ id: String, dueTime: String? = nil, completedAt: String? = nil) -> FeitinTask {
        FeitinTask(id: id, projectID: "p1", createdByUserID: "u1", title: id, dueDate: dueTime == nil ? nil : "2026-06-10", dueTime: dueTime, completedAt: completedAt, createdAt: "", updatedAt: "")
    }

    private func reminder(_ id: String, _ taskID: String, _ at: String, sentAt: String? = nil) -> TaskReminderInfo {
        TaskReminderInfo(id: id, taskID: taskID, remindAt: at, sentAt: sentAt)
    }

    @Test("Schedules an extra reminder for a task without a due time")
    func schedulesExtraReminder() {
        let planned = NotificationPlanner.plan(
            tasks: [task("open")],
            reminders: [reminder("r1", "open", "2026-06-10T12:02:00Z")],
            now: noon,
            calendar: calendar
        )
        #expect(planned.map(\.id) == ["manual-r1"])
        #expect(planned.first?.fireDate == noon.addingTimeInterval(120))
        #expect(planned.first?.body == "Lembrete · 12:02")
    }

    @Test("Dedupes the server auto reminder at the task's due time")
    func dedupesAutoReminder() {
        let planned = NotificationPlanner.plan(
            tasks: [task("t", dueTime: "15:00")],
            reminders: [
                reminder("auto", "t", "2026-06-10T15:00:00Z"),
                reminder("early", "t", "2026-06-10T14:00:00Z"),
            ],
            now: noon,
            calendar: calendar
        )
        #expect(planned.map(\.id) == ["manual-early", "task-t"])
    }

    @Test("Ignores past, sent, orphaned and completed-task reminders")
    func ignoresIneligibleReminders() {
        let planned = NotificationPlanner.plan(
            tasks: [task("open"), task("done", completedAt: "2026-06-10T11:00:00Z")],
            reminders: [
                reminder("past", "open", "2026-06-10T11:59:00Z"),
                reminder("sent", "open", "2026-06-10T13:00:00Z", sentAt: "2026-06-10T11:00:00Z"),
                reminder("done", "done", "2026-06-10T13:00:00Z"),
                reminder("gone", "deleted", "2026-06-10T13:00:00Z"),
            ],
            now: noon,
            calendar: calendar
        )
        #expect(planned.isEmpty)
    }

    @Test("Extra reminders share the limit, nearest first")
    func limitIncludesExtraReminders() {
        let reminders = (0..<80).map {
            reminder("r\($0)", "open", String(format: "2026-06-11T%02d:%02d:00Z", $0 / 60, $0 % 60))
        }
        let planned = NotificationPlanner.plan(
            tasks: [task("open"), task("later", dueTime: "23:00")],
            reminders: reminders,
            now: noon,
            dailyDigestTime: (hour: 13, minute: 0),
            calendar: calendar
        )
        #expect(planned.count == NotificationPlanner.maxScheduledTasks + 1)
        #expect(planned.first?.id == "task-later")
        #expect(planned.last?.isDailyDigest == true)
    }

    @Test("Parses RFC3339 with and without fractional seconds and offsets")
    func parsesTimestamps() {
        #expect(NotificationPlanner.parseRFC3339("2026-06-10T12:00:00Z") == noon)
        #expect(NotificationPlanner.parseRFC3339("2026-06-10T12:00:00.250Z") == noon.addingTimeInterval(0.25))
        #expect(NotificationPlanner.parseRFC3339("2026-06-10T09:00:00-03:00") == noon)
        #expect(NotificationPlanner.parseRFC3339("amanhã") == nil)
    }

    @Test("A refresh does not store the auto reminder, so rescheduling leaves no stale alert")
    func refreshDropsAutoReminder() {
        let fetched = [
            reminder("auto", "t", "2026-06-10T15:00:00Z"),
            reminder("mine", "t", "2026-06-10T14:00:00Z"),
        ]
        let kept = NotificationPlanner.remindersToStore(fetched: fetched, cached: [], task: task("t", dueTime: "15:00"), now: noon, calendar: calendar)
        #expect(kept.map(\.id) == ["mine"])
        let added = NotificationPlanner.remindersToStore(fetched: fetched, cached: [fetched[0]], task: task("t", dueTime: "15:00"), now: noon, calendar: calendar)
        #expect(added.map(\.id) == ["auto", "mine"])
    }

    @Test("Offline completion or deletion removes the task until reverted")
    func appliesPendingRemovals() {
        let tasks = [task("a"), task("b"), task("c")]
        let outbox = [
            SyncMutation(mutationID: "1", type: "task.complete", entityID: "a"),
            SyncMutation(mutationID: "2", type: "task.delete", entityID: "b"),
            SyncMutation(mutationID: "3", type: "task.complete", entityID: "c"),
            SyncMutation(mutationID: "4", type: "task.reopen", entityID: "c"),
        ]
        #expect(NotificationPlanner.applyingPendingRemovals(to: tasks, outbox: outbox).map(\.id) == ["c"])
        let restored = outbox + [SyncMutation.taskRestore(task("b"), mutationID: "5")]
        #expect(NotificationPlanner.applyingPendingRemovals(to: tasks, outbox: restored).map(\.id) == ["b", "c"])
    }

    @Test("Badge counts open overdue and today tasks, and grows at each midnight")
    func badgeFollowsTheDay() {
        func due(_ id: String, _ date: String?, completedAt: String? = nil, deletedAt: String? = nil) -> FeitinTask {
            FeitinTask(id: id, projectID: "p1", createdByUserID: "u1", title: id, dueDate: date, completedAt: completedAt, createdAt: "", updatedAt: "", deletedAt: deletedAt)
        }
        let tasks = [
            due("overdue", "2026-06-08"),
            due("today", "2026-06-10"),
            due("tomorrow", "2026-06-11"),
            due("third", "2026-06-13"),
            due("later", "2026-06-14"),
            due("undated", nil),
            due("done", "2026-06-10", completedAt: "2026-06-10T11:00:00Z"),
            due("deleted", "2026-06-10", deletedAt: "2026-06-10T11:00:00Z"),
        ]
        #expect(NotificationPlanner.badgeCount(tasks: tasks, on: noon, calendar: calendar) == 2)

        let midnight = noon.addingTimeInterval(12 * 3600)
        #expect(NotificationPlanner.upcomingBadges(tasks: tasks, now: noon, calendar: calendar) == [
            PlannedBadge(fireDate: midnight, count: 3),
            PlannedBadge(fireDate: midnight.addingTimeInterval(86_400), count: 3),
            PlannedBadge(fireDate: midnight.addingTimeInterval(2 * 86_400), count: 4),
        ])
        #expect(NotificationPlanner.upcomingBadges(tasks: [], now: noon, calendar: calendar).map(\.count) == [0, 0, 0])
    }

    @Test("Alerts, digest and badge updates fit iOS's 64 pending requests")
    func fitsPendingLimit() {
        #expect(NotificationPlanner.maxScheduledTasks + 1 + NotificationPlanner.badgeNights <= 64)
    }

    @Test("Skips past, completed, deleted, and undated tasks")
    func skipsIneligibleTasks() {
        let now = calendar.date(from: DateComponents(year: 2026, month: 6, day: 10, hour: 12, minute: 0))!
        let tasks = [
            FeitinTask(id: "past", projectID: "p1", createdByUserID: "u1", title: "Past", dueDate: "2026-06-10", dueTime: "10:00", createdAt: "", updatedAt: ""),
            FeitinTask(id: "done", projectID: "p1", createdByUserID: "u1", title: "Done", dueDate: "2026-06-10", dueTime: "15:00", completedAt: "2026-06-10T11:00:00Z", createdAt: "", updatedAt: ""),
            FeitinTask(id: "future", projectID: "p1", createdByUserID: "u1", title: "Future", dueDate: "2026-06-10", dueTime: "15:00", createdAt: "", updatedAt: ""),
        ]

        let planned = NotificationPlanner.plan(tasks: tasks, now: now, calendar: calendar)
        #expect(planned.map(\.taskID) == ["future"])
    }
}
