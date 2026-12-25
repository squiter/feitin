import Foundation
import UserNotifications
import FeitinCore

@MainActor
final class LocalNotificationManager: NSObject, UNUserNotificationCenterDelegate {
    static let shared = LocalNotificationManager()

    private let center = UNUserNotificationCenter.current()
    private let managedPrefix = "feitin.local."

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

    /// Reconciles local UNCalendarNotificationTrigger requests from FeitinCore.NotificationPlanner.
    /// Works 100% offline and in Low Power Mode.
    func reconcile(
        tasks: [FeitinTask],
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
        let planned = NotificationPlanner.plan(
            tasks: tasks,
            now: Date(),
            dailyDigestTime: digestTuple
        )

        for item in planned {
            let content = UNMutableNotificationContent()
            content.title = item.title
            content.body = item.body
            content.sound = .default

            let components = Calendar.current.dateComponents(
                [.year, .month, .day, .hour, .minute],
                from: item.fireDate
            )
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
