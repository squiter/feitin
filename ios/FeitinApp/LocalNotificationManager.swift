import Foundation
import UserNotifications
import FeitinCore

@MainActor
final class LocalNotificationManager: NSObject, UNUserNotificationCenterDelegate {
    static let shared = LocalNotificationManager()

    private let center = UNUserNotificationCenter.current()
    private let managedPrefix = "feitin.local."
    private let storedRemindersPrefix = "feitin.reminders|"
    private var lastReconcile: Task<Void, Never>?

    private override init() {
        super.init()
        center.delegate = self
    }

    func requestAuthorization() async -> Bool {
        do {
            return try await center.requestAuthorization(options: [.alert, .sound, .badge])
        } catch {
            return false
        }
    }

    /// Always show banners, sound, and notification center entries even when the app is in the foreground.
    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification
    ) async -> UNNotificationPresentationOptions {
        [.banner, .sound, .list]
    }

    /// Extra task reminders kept on this device, isolated per `scope` (server and account).
    func storedReminders(scope: String) -> [TaskReminderInfo] {
        guard let data = UserDefaults.standard.data(forKey: storedRemindersPrefix + scope) else { return [] }
        do {
            return try JSONDecoder().decode([TaskReminderInfo].self, from: data)
        } catch {
            // Unreadable cache: discard it; opening a task fetches its reminders again.
            UserDefaults.standard.removeObject(forKey: storedRemindersPrefix + scope)
            return []
        }
    }

    func storeReminders(_ reminders: [TaskReminderInfo], scope: String) {
        let now = Date()
        let upcoming = reminders.filter {
            $0.sentAt == nil && (NotificationPlanner.parseRFC3339($0.remindAt).map { $0 > now } ?? false)
        }
        do {
            UserDefaults.standard.set(try JSONEncoder().encode(upcoming), forKey: storedRemindersPrefix + scope)
        } catch {
            assertionFailure("TaskReminderInfo must encode: \(error)")
        }
    }

    func removeAllStoredReminders() {
        for key in UserDefaults.standard.dictionaryRepresentation().keys where key.hasPrefix(storedRemindersPrefix) {
            UserDefaults.standard.removeObject(forKey: key)
        }
    }

    /// Reconciles local UNCalendarNotificationTrigger requests from FeitinCore.NotificationPlanner.
    /// Works 100% offline and in Low Power Mode. Calls run one at a time, in order, so an older
    /// snapshot can never re-add an alert that a newer one cancelled.
    func reconcile(
        tasks: [FeitinTask],
        reminders: [TaskReminderInfo],
        dailyDigestEnabled: Bool,
        dailyDigestTime: String
    ) async {
        let previous = lastReconcile
        let current = Task {
            await previous?.value
            await apply(
                tasks: tasks,
                reminders: reminders,
                dailyDigestEnabled: dailyDigestEnabled,
                dailyDigestTime: dailyDigestTime
            )
        }
        lastReconcile = current
        await current.value
    }

    private func apply(
        tasks: [FeitinTask],
        reminders: [TaskReminderInfo],
        dailyDigestEnabled: Bool,
        dailyDigestTime: String
    ) async {
        let pending = await center.pendingNotificationRequests()
        let managedIDs = pending
            .map(\.identifier)
            .filter { $0.hasPrefix(managedPrefix) }
        center.removePendingNotificationRequests(withIdentifiers: managedIDs)

        let digestTuple: (hour: Int, minute: Int)? = {
            guard dailyDigestEnabled else { return nil }
            let parts = dailyDigestTime.split(separator: ":").compactMap { Int($0) }
            guard parts.count == 2 else { return (8, 0) }
            return (parts[0], parts[1])
        }()
        let calendar = NotificationPlanner.deviceCalendar
        let planned = NotificationPlanner.plan(
            tasks: tasks,
            reminders: reminders,
            now: Date(),
            dailyDigestTime: digestTuple,
            calendar: calendar
        )

        for item in planned {
            let content = UNMutableNotificationContent()
            content.title = item.title
            content.body = item.body
            content.sound = .default

            // Seconds matter: truncating them can put the trigger in the past, where it never fires.
            var components = calendar.dateComponents(
                [.year, .month, .day, .hour, .minute, .second],
                from: item.fireDate
            )
            components.calendar = calendar
            let trigger = UNCalendarNotificationTrigger(dateMatching: components, repeats: false)
            let request = UNNotificationRequest(
                identifier: "\(managedPrefix)\(item.id)",
                content: content,
                trigger: trigger
            )
            try? await center.add(request)
        }
    }
}
