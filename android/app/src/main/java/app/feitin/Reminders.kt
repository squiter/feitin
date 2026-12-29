package app.feitin

import android.Manifest
import android.annotation.SuppressLint
import android.app.AlarmManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.SharedPreferences
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import org.json.JSONObject
import java.time.LocalDate
import java.time.ZoneId

object Reminders {
    const val CHANNEL_REMINDERS = "feitin_reminders"
    const val CHANNEL_DIGEST = "feitin_digest"
    const val ACTION_FIRE_REMINDER = "app.feitin.ACTION_FIRE_REMINDER"
    const val EXTRA_TASK_ID = "task_id"

    private const val EXTRA_NOTIFICATION_ID = "notification_id"
    private const val EXTRA_TITLE = "title"
    private const val EXTRA_BODY = "body"
    private const val EXTRA_IS_DAILY_DIGEST = "is_daily_digest"

    private const val PREFS_NAME = "feitin_reminders"
    private const val KEY_LOCAL_ENABLED = "local_notifications_enabled"
    private const val KEY_DIGEST_ENABLED = "daily_digest_enabled"
    private const val KEY_DIGEST_TIME = "daily_digest_time"
    private const val KEY_PROMPT_DISMISSED = "prompt_dismissed"
    private const val KEY_ACTIVE_USER_ID = "active_user_id"
    private const val KEY_SNAPSHOT_TASKS = "snapshot_tasks"
    private const val KEY_MANUAL_REMINDERS = "manual_reminders"
    private const val KEY_SCHEDULED_IDS = "scheduled_ids"
    private const val KEY_REQUEST_CODES = "request_codes_json"
    private const val KEY_NEXT_REQUEST_CODE = "next_request_code"

    private val lock = Any()

    fun update(context: Context, state: Workspace) {
        val appContext = context.applicationContext
        synchronized(lock) {
            val prefs = prefs(appContext)
            val prevUserId = prefs.getString(KEY_ACTIVE_USER_ID, null)
            if (prevUserId != null && prevUserId != state.user.id) {
                cancelAllAlarmsLocked(appContext, prefs)
                prefs.edit()
                    .remove(KEY_MANUAL_REMINDERS)
                    .remove(KEY_SNAPSHOT_TASKS)
                    .apply()
            }

            val activeTaskIds = state.tasks
                .asSequence()
                .filter { it.deletedAt == null && it.completedAt == null }
                .mapTo(HashSet()) { it.id }
            val currentManual = ReminderJson.decodeManualReminders(prefs.getString(KEY_MANUAL_REMINDERS, null))
                .filter { it.taskId in activeTaskIds && it.sentAt == null }

            prefs.edit()
                .putString(KEY_ACTIVE_USER_ID, state.user.id)
                .putString(KEY_SNAPSHOT_TASKS, ReminderJson.encodeSnapshotTasks(state.tasks))
                .putString(KEY_MANUAL_REMINDERS, ReminderJson.encodeManualReminders(currentManual))
                .apply()

            reconcileLocked(appContext, prefs, state.tasks, currentManual)
        }
    }

    fun clear(context: Context) {
        val appContext = context.applicationContext
        synchronized(lock) {
            val prefs = prefs(appContext)
            cancelAllAlarmsLocked(appContext, prefs)
            val nm = appContext.getSystemService(NotificationManager::class.java)
            nm?.cancelAll()
            prefs.edit()
                .remove(KEY_ACTIVE_USER_ID)
                .remove(KEY_DIGEST_ENABLED)
                .remove(KEY_DIGEST_TIME)
                .remove(KEY_SNAPSHOT_TASKS)
                .remove(KEY_MANUAL_REMINDERS)
                .remove(KEY_SCHEDULED_IDS)
                .remove(KEY_REQUEST_CODES)
                .remove(KEY_NEXT_REQUEST_CODE)
                .apply()
        }
    }

    internal fun hasActiveUser(context: Context): Boolean =
        !prefs(context.applicationContext).getString(KEY_ACTIVE_USER_ID, null).isNullOrEmpty()

    internal fun reconcileFromStorage(context: Context) {
        val appContext = context.applicationContext
        synchronized(lock) {
            val prefs = prefs(appContext)
            if (prefs.getString(KEY_ACTIVE_USER_ID, null).isNullOrEmpty()) return
            val snapshot = ReminderJson.decodeSnapshotTasks(prefs.getString(KEY_SNAPSHOT_TASKS, null))
            val tasks = ReminderJson.snapshotToTasks(snapshot)
            val manual = ReminderJson.decodeManualReminders(prefs.getString(KEY_MANUAL_REMINDERS, null))
            reconcileLocked(appContext, prefs, tasks, manual)
        }
    }

    internal fun readSnapshotTasks(context: Context): List<ReminderSnapshotTask> {
        val appContext = context.applicationContext
        synchronized(lock) {
            return ReminderJson.decodeSnapshotTasks(prefs(appContext).getString(KEY_SNAPSHOT_TASKS, null))
        }
    }

    internal fun replaceManualRemindersForTask(context: Context, taskId: String, reminders: List<TaskReminder>) {
        val appContext = context.applicationContext
        synchronized(lock) {
            val prefs = prefs(appContext)
            val existing = ReminderJson.decodeManualReminders(prefs.getString(KEY_MANUAL_REMINDERS, null))
                .filter { it.taskId != taskId }
            val merged = existing + reminders.filter { it.sentAt == null }
            prefs.edit().putString(KEY_MANUAL_REMINDERS, ReminderJson.encodeManualReminders(merged)).apply()
            reconcileFromStorageLocked(appContext, prefs)
        }
    }

    internal fun upsertManualReminder(context: Context, reminder: TaskReminder) {
        val appContext = context.applicationContext
        synchronized(lock) {
            val prefs = prefs(appContext)
            val existing = ReminderJson.decodeManualReminders(prefs.getString(KEY_MANUAL_REMINDERS, null))
                .filter { it.id != reminder.id }
            val merged = if (reminder.sentAt == null) existing + reminder else existing
            prefs.edit().putString(KEY_MANUAL_REMINDERS, ReminderJson.encodeManualReminders(merged)).apply()
            reconcileFromStorageLocked(appContext, prefs)
        }
    }

    internal fun removeManualReminder(context: Context, reminderId: String) {
        val appContext = context.applicationContext
        synchronized(lock) {
            val prefs = prefs(appContext)
            val existing = ReminderJson.decodeManualReminders(prefs.getString(KEY_MANUAL_REMINDERS, null))
                .filter { it.id != reminderId }
            prefs.edit().putString(KEY_MANUAL_REMINDERS, ReminderJson.encodeManualReminders(existing)).apply()
            reconcileFromStorageLocked(appContext, prefs)
        }
    }

    internal fun getCachedRemindersForTask(context: Context, taskId: String): List<TaskReminder> {
        val appContext = context.applicationContext
        synchronized(lock) {
            return ReminderJson.decodeManualReminders(prefs(appContext).getString(KEY_MANUAL_REMINDERS, null))
                .filter { it.taskId == taskId }
                .sortedBy { it.remindAt }
        }
    }

    internal fun isLocalNotificationsEnabled(context: Context): Boolean =
        prefs(context.applicationContext).getBoolean(KEY_LOCAL_ENABLED, true)

    internal fun setLocalNotificationsEnabled(context: Context, enabled: Boolean) {
        val appContext = context.applicationContext
        synchronized(lock) {
            val prefs = prefs(appContext)
            prefs.edit().putBoolean(KEY_LOCAL_ENABLED, enabled).apply()
            reconcileFromStorageLocked(appContext, prefs)
        }
    }

    internal fun isDailyDigestEnabled(context: Context): Boolean =
        prefs(context.applicationContext).getBoolean(KEY_DIGEST_ENABLED, false)

    internal fun getDailyDigestTime(context: Context): String =
        prefs(context.applicationContext).getString(KEY_DIGEST_TIME, RemindersPlanner.DEFAULT_DIGEST_TIME)
            ?: RemindersPlanner.DEFAULT_DIGEST_TIME

    internal fun setDailyDigestPreferences(context: Context, enabled: Boolean, time: String) {
        val appContext = context.applicationContext
        val (h, m) = RemindersPlanner.parseDigestTime(time)
        val formatted = RemindersPlanner.formatDigestTime(h, m)
        synchronized(lock) {
            val prefs = prefs(appContext)
            prefs.edit()
                .putBoolean(KEY_DIGEST_ENABLED, enabled)
                .putString(KEY_DIGEST_TIME, formatted)
                .apply()
            reconcileFromStorageLocked(appContext, prefs)
        }
    }

    internal fun isPromptDismissed(context: Context): Boolean =
        prefs(context.applicationContext).getBoolean(KEY_PROMPT_DISMISSED, false)

    internal fun setPromptDismissed(context: Context, dismissed: Boolean) {
        prefs(context.applicationContext).edit().putBoolean(KEY_PROMPT_DISMISSED, dismissed).apply()
    }

    internal fun hasNotificationPermission(context: Context): Boolean {
        val nm = context.getSystemService(NotificationManager::class.java)
        val osEnabled = nm?.areNotificationsEnabled() ?: true
        if (!osEnabled) return false
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
        } else {
            true
        }
    }

    internal fun canScheduleExactAlarms(context: Context): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return true
        val am = context.getSystemService(AlarmManager::class.java) ?: return false
        return am.canScheduleExactAlarms()
    }

    internal fun canShowReminders(context: Context): Boolean = hasNotificationPermission(context) &&
        context.getSystemService(NotificationManager::class.java)
            ?.getNotificationChannel(CHANNEL_REMINDERS)?.importance != NotificationManager.IMPORTANCE_NONE

    internal fun buildNotificationSettingsIntent(context: Context): Intent {
        val channelBlocked = hasNotificationPermission(context) && !canShowReminders(context)
        val action = if (channelBlocked) Settings.ACTION_CHANNEL_NOTIFICATION_SETTINGS
            else Settings.ACTION_APP_NOTIFICATION_SETTINGS
        return Intent(action).apply {
            putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
            if (channelBlocked) putExtra(Settings.EXTRA_CHANNEL_ID, CHANNEL_REMINDERS)
        }
    }

    internal fun buildExactAlarmSettingsIntent(context: Context): Intent? =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            Intent(Settings.ACTION_REQUEST_SCHEDULE_EXACT_ALARM).apply {
                data = Uri.fromParts("package", context.packageName, null)
            }
        } else {
            null
        }

    internal fun postNotification(
        context: Context,
        notificationId: String,
        taskId: String?,
        title: String,
        body: String,
        isDailyDigest: Boolean,
        badgeCount: Int = 0,
    ) {
        val appContext = context.applicationContext
        if (!isLocalNotificationsEnabled(appContext) || !hasNotificationPermission(appContext)) return
        ensureChannels(appContext)

        val nm = appContext.getSystemService(NotificationManager::class.java) ?: return
        val requestCode = synchronized(lock) {
            getOrCreateRequestCode(prefs(appContext), notificationId)
        }

        val launchIntent = (appContext.packageManager.getLaunchIntentForPackage(appContext.packageName)
            ?: Intent().setClassName(appContext, "app.feitin.MainActivity")).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP
            if (taskId != null) {
                putExtra(EXTRA_TASK_ID, taskId)
            } else {
                removeExtra(EXTRA_TASK_ID)
            }
            data = Uri.parse("feitin://open/${Uri.encode(taskId ?: "today")}")
        }

        val contentIntent = PendingIntent.getActivity(
            appContext,
            requestCode,
            launchIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val channelId = if (isDailyDigest) CHANNEL_DIGEST else CHANNEL_REMINDERS
        val notification = Notification.Builder(appContext, channelId)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(title)
            .setContentText(body)
            .setStyle(Notification.BigTextStyle().bigText(body))
            .setContentIntent(contentIntent)
            .setNumber(badgeCount)
            .setAutoCancel(true)
            .setCategory(Notification.CATEGORY_REMINDER)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .build()

        nm.notify(notificationId, requestCode, notification)
    }

    internal fun markFiredAndRemoveId(context: Context, notificationId: String) {
        val appContext = context.applicationContext
        synchronized(lock) {
            val prefs = prefs(appContext)
            val prev = prefs.getStringSet(KEY_SCHEDULED_IDS, emptySet())?.toMutableSet() ?: return
            if (prev.remove(notificationId)) {
                prefs.edit().putStringSet(KEY_SCHEDULED_IDS, prev).apply()
            }
        }
    }

    private fun reconcileFromStorageLocked(appContext: Context, prefs: SharedPreferences) {
        if (prefs.getString(KEY_ACTIVE_USER_ID, null).isNullOrEmpty()) return
        val snapshot = ReminderJson.decodeSnapshotTasks(prefs.getString(KEY_SNAPSHOT_TASKS, null))
        val tasks = ReminderJson.snapshotToTasks(snapshot)
        val manual = ReminderJson.decodeManualReminders(prefs.getString(KEY_MANUAL_REMINDERS, null))
        reconcileLocked(appContext, prefs, tasks, manual)
    }

    private fun reconcileLocked(
        appContext: Context,
        prefs: SharedPreferences,
        tasks: List<Task>,
        manualReminders: List<TaskReminder>,
    ) {
        ensureChannels(appContext)

        val enabled = prefs.getBoolean(KEY_LOCAL_ENABLED, true) && hasNotificationPermission(appContext)
        val digestEnabled = prefs.getBoolean(KEY_DIGEST_ENABLED, false)
        val digestTimeRaw = prefs.getString(KEY_DIGEST_TIME, RemindersPlanner.DEFAULT_DIGEST_TIME)
            ?: RemindersPlanner.DEFAULT_DIGEST_TIME

        val planned = if (enabled) {
            val digestTuple = if (digestEnabled) RemindersPlanner.parseDigestTime(digestTimeRaw) else null
            RemindersPlanner.plan(
                tasks = tasks,
                manualReminders = manualReminders,
                nowMillis = System.currentTimeMillis(),
                zoneId = ZoneId.systemDefault(),
                dailyDigestTime = digestTuple,
            )
        } else {
            emptyList()
        }

        val previousIds = prefs.getStringSet(KEY_SCHEDULED_IDS, emptySet())?.toSet() ?: emptySet()
        val plannedIds = planned.mapTo(LinkedHashSet()) { it.id }
        val toCancel = RemindersPlanner.diffNotificationIds(previousIds, plannedIds)

        val alarmManager = appContext.getSystemService(AlarmManager::class.java)
        val notificationManager = appContext.getSystemService(NotificationManager::class.java)
        val codeMap = loadRequestCodes(prefs)

        for (id in toCancel) {
            val code = codeMap[id] ?: continue
            cancelAlarmForId(appContext, alarmManager, id, code)
            notificationManager?.cancel(id, code)
        }

        if (alarmManager != null) {
            for (item in planned) {
                val code = getOrCreateRequestCode(prefs, item.id, codeMap)
                scheduleAlarm(appContext, alarmManager, item, code)
            }
        }

        if (codeMap.size > 200) {
            codeMap.keys.retainAll(plannedIds)
        }
        saveRequestCodes(prefs, codeMap)
        prefs.edit().putStringSet(KEY_SCHEDULED_IDS, plannedIds).apply()
    }

    private fun cancelAllAlarmsLocked(appContext: Context, prefs: SharedPreferences) {
        val alarmManager = appContext.getSystemService(AlarmManager::class.java)
        val scheduled = prefs.getStringSet(KEY_SCHEDULED_IDS, emptySet())?.toSet() ?: emptySet()
        val codeMap = loadRequestCodes(prefs)
        val allIds = scheduled + codeMap.keys
        for (id in allIds) {
            val code = codeMap[id] ?: continue
            cancelAlarmForId(appContext, alarmManager, id, code)
        }
    }

    private fun cancelAlarmForId(
        appContext: Context,
        alarmManager: AlarmManager?,
        notificationId: String,
        requestCode: Int,
    ) {
        val intent = buildReceiverIntent(appContext, notificationId)
        val pi = PendingIntent.getBroadcast(
            appContext,
            requestCode,
            intent,
            PendingIntent.FLAG_NO_CREATE or PendingIntent.FLAG_IMMUTABLE,
        )
        if (pi != null) {
            alarmManager?.cancel(pi)
            pi.cancel()
        }
    }

    @SuppressLint("MissingPermission")
    private fun scheduleAlarm(
        appContext: Context,
        alarmManager: AlarmManager,
        item: PlannedNotification,
        requestCode: Int,
    ) {
        val intent = buildReceiverIntent(appContext, item.id).apply {
            putExtra(EXTRA_NOTIFICATION_ID, item.id)
            putExtra(EXTRA_TITLE, item.title)
            putExtra(EXTRA_BODY, item.body)
            putExtra(EXTRA_IS_DAILY_DIGEST, item.isDailyDigest)
            if (item.taskId != null) {
                putExtra(EXTRA_TASK_ID, item.taskId)
            }
        }
        val pi = PendingIntent.getBroadcast(
            appContext,
            requestCode,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val canExact = Build.VERSION.SDK_INT < Build.VERSION_CODES.S || alarmManager.canScheduleExactAlarms()
        if (canExact) {
            try {
                alarmManager.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, item.fireAtMillis, pi)
                return
            } catch (_: SecurityException) {
                // Fall back to inexact alarm if exact alarm permission was revoked concurrently.
            }
        }
        alarmManager.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, item.fireAtMillis, pi)
    }

    private fun buildReceiverIntent(appContext: Context, notificationId: String): Intent =
        Intent(appContext, ReminderReceiver::class.java).apply {
            action = ACTION_FIRE_REMINDER
            data = Uri.parse("feitin://reminder/${Uri.encode(notificationId)}")
        }

    private fun ensureChannels(appContext: Context) {
        val nm = appContext.getSystemService(NotificationManager::class.java) ?: return
        if (nm.getNotificationChannel(CHANNEL_REMINDERS) == null) {
            val remindersChannel = NotificationChannel(
                CHANNEL_REMINDERS,
                "Lembretes de tarefas",
                NotificationManager.IMPORTANCE_HIGH,
            ).apply {
                description = "Notificações no horário agendado das suas tarefas"
                enableVibration(true)
                setShowBadge(true)
            }
            nm.createNotificationChannel(remindersChannel)
        }
        if (nm.getNotificationChannel(CHANNEL_DIGEST) == null) {
            val digestChannel = NotificationChannel(
                CHANNEL_DIGEST,
                "Resumo diário",
                NotificationManager.IMPORTANCE_DEFAULT,
            ).apply {
                description = "Resumo diário com suas tarefas de hoje e atrasadas"
                setShowBadge(true)
            }
            nm.createNotificationChannel(digestChannel)
        }
    }

    private fun prefs(appContext: Context): SharedPreferences =
        appContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    private fun loadRequestCodes(prefs: SharedPreferences): MutableMap<String, Int> {
        val raw = prefs.getString(KEY_REQUEST_CODES, null) ?: return HashMap()
        return try {
            val obj = JSONObject(raw)
            val map = HashMap<String, Int>(obj.length())
            val keys = obj.keys()
            while (keys.hasNext()) {
                val k = keys.next()
                val v = obj.optInt(k, 0)
                if (v > 0) map[k] = v
            }
            map
        } catch (_: Exception) {
            HashMap()
        }
    }

    private fun saveRequestCodes(prefs: SharedPreferences, map: Map<String, Int>) {
        val obj = JSONObject()
        for ((k, v) in map) {
            obj.put(k, v)
        }
        prefs.edit().putString(KEY_REQUEST_CODES, obj.toString()).apply()
    }

    private fun getOrCreateRequestCode(
        prefs: SharedPreferences,
        notificationId: String,
        cache: MutableMap<String, Int>? = null,
    ): Int {
        val map = cache ?: loadRequestCodes(prefs)
        map[notificationId]?.let { return it }
        var next = prefs.getInt(KEY_NEXT_REQUEST_CODE, 1000)
        if (next <= 0 || next > 2_000_000_000) next = 1000
        val assigned = next
        map[notificationId] = assigned
        prefs.edit().putInt(KEY_NEXT_REQUEST_CODE, assigned + 1).apply()
        if (cache == null) {
            saveRequestCodes(prefs, map)
        }
        return assigned
    }
}

class ReminderReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            Reminders.ACTION_FIRE_REMINDER -> handleFireReminder(context, intent)
            Intent.ACTION_BOOT_COMPLETED,
            Intent.ACTION_MY_PACKAGE_REPLACED,
            Intent.ACTION_TIME_CHANGED,
            Intent.ACTION_TIMEZONE_CHANGED,
            -> Reminders.reconcileFromStorage(context)
            else -> if (
                Build.VERSION.SDK_INT >= Build.VERSION_CODES.S &&
                intent.action == AlarmManager.ACTION_SCHEDULE_EXACT_ALARM_PERMISSION_STATE_CHANGED
            ) {
                Reminders.reconcileFromStorage(context)
            }
        }
    }

    private fun handleFireReminder(context: Context, intent: Intent) {
        val notificationId = intent.getStringExtra("notification_id") ?: return
        if (!Reminders.hasActiveUser(context)) {
            Reminders.clear(context)
            return
        }
        val isDailyDigest = intent.getBooleanExtra("is_daily_digest", false)

        if (isDailyDigest) {
            if (Reminders.isDailyDigestEnabled(context)) {
                val snapshot = Reminders.readSnapshotTasks(context)
                val counts = RemindersPlanner.countDigestTasks(snapshot, LocalDate.now())
                val body = RemindersPlanner.formatDailyDigestBody(counts.todayCount, counts.overdueCount)
                if (body != null) {
                    Reminders.postNotification(
                        context = context,
                        notificationId = notificationId,
                        taskId = null,
                        title = "Resumo do dia · Feitin",
                        body = body,
                        isDailyDigest = true,
                        badgeCount = counts.total,
                    )
                }
            }
            Reminders.reconcileFromStorage(context)
            return
        }

        val taskId = intent.getStringExtra(Reminders.EXTRA_TASK_ID)
        val snapshot = Reminders.readSnapshotTasks(context)
        if (taskId == null || snapshot.none { it.id == taskId }) {
            Reminders.markFiredAndRemoveId(context, notificationId)
            Reminders.reconcileFromStorage(context)
            return
        }

        val title = intent.getStringExtra("title") ?: "Lembrete · Feitin"
        val body = intent.getStringExtra("body") ?: "Lembrete agendado"
        Reminders.postNotification(
            context = context,
            notificationId = notificationId,
            taskId = taskId,
            title = title,
            body = body,
            isDailyDigest = false,
        )
        Reminders.markFiredAndRemoveId(context, notificationId)
        Reminders.reconcileFromStorage(context)
    }
}

internal object RemindersApi {
    suspend fun fetchTaskReminders(api: Api, taskId: String): List<TaskReminder> {
        val res = api.request("/api/v1/tasks/${Uri.encode(taskId)}/reminders")
        return ReminderJson.parseRemindersList(res)
    }

    suspend fun createTaskReminder(api: Api, taskId: String, remindAtRfc3339: String): TaskReminder? {
        val body = JSONObject().put("remind_at", remindAtRfc3339)
        val res = api.request(
            path = "/api/v1/tasks/${Uri.encode(taskId)}/reminders",
            method = "POST",
            body = body,
        )
        val obj = res.optJSONObject("reminder") ?: return null
        return ReminderJson.parseReminder(obj)
    }

    suspend fun deleteTaskReminder(api: Api, reminderId: String) {
        api.request(
            path = "/api/v1/reminders/${Uri.encode(reminderId)}",
            method = "DELETE",
        )
    }

    suspend fun fetchPushPreferences(api: Api): PushPreferences {
        val res = api.request("/api/v1/push/preferences")
        return ReminderJson.parsePushPreferences(res)
    }

    suspend fun updatePushPreferences(api: Api, prefs: PushPreferences): PushPreferences {
        val body = JSONObject()
            .put("daily_digest_enabled", prefs.dailyDigestEnabled)
            .put("daily_digest_time", prefs.dailyDigestTime)
        val res = api.request(
            path = "/api/v1/push/preferences",
            method = "PATCH",
            body = body,
        )
        return ReminderJson.parsePushPreferences(res)
    }
}
