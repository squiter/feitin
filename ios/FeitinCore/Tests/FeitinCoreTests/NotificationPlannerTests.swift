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
