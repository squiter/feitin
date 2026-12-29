package app.feitin

import android.app.Application
import android.media.AudioManager
import android.media.ToneGenerator
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import java.io.IOException
import java.time.Instant
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import org.json.JSONObject

internal data class Notice(val text: String, val undo: (() -> Unit)? = null)

class AccountModel(app: Application) : AndroidViewModel(app) {
    private val storage = Storage(app)
    internal val store = MutableStateFlow<Store?>(null)
    internal val loading = MutableStateFlow(true)
    internal val warning = MutableStateFlow<String?>(null)
    private val prefs = app.getSharedPreferences("appearance", 0)
    val preferences = MutableStateFlow(Preferences(prefs.getString("theme", null) ?: "dark", prefs.getBoolean("sound", true)))

    init {
        viewModelScope.launch {
            try {
                val session = withContext(Dispatchers.IO) { storage.restore() }
                if (session != null) open(session)
                else withContext(Dispatchers.IO) { Reminders.clear(app) }
            } catch (_: Exception) {
                warning.value = "Não foi possível abrir os dados locais. Entre novamente."
            } finally {
                loading.value = false
            }
        }
    }

    suspend fun login(response: JSONObject) {
        val session = codec.decodeFromString<Session>(response.toString())
        require(session.sessionToken.isNotBlank())
        withContext(Dispatchers.IO) { storage.remember(session) }
        open(session)
    }

    private suspend fun open(session: Session) {
        val cache = withContext(Dispatchers.IO) { storage.load(session.user) }
        store.value = Store(getApplication(), session, storage, cache, this)
    }

    internal fun changePreferences(value: Preferences) {
        preferences.value = value
        prefs.edit().putString("theme", value.theme).putBoolean("sound", value.sound).apply()
    }

    internal fun close(current: Store, expired: Boolean) {
        if (store.value !== current) return
        loading.value = true
        store.value = null
        viewModelScope.launch {
            current.stop()
            if (expired) warning.value = "Sua sessão expirou. Entre novamente para sincronizar."
            loading.value = false
            if (!expired) try {
                current.api.request("/api/v1/auth/logout", "POST")
            } catch (_: IOException) {
                warning.value = "Sessão encerrada no aparelho. Não foi possível confirmar a saída no servidor."
            }
        }
    }
}

class Store internal constructor(
    private val app: Application, session: Session, private val storage: Storage,
    initial: Snapshot, private val account: AccountModel,
) {
    val api = Api(session.sessionToken)
    private val user = session.user
    private val job = SupervisorJob(account.viewModelScope.coroutineContext.job)
    private val scope = CoroutineScope(job + Dispatchers.IO)
    private val edits = Mutex()
    private val network = Mutex()
    private var snapshot = initial
    private val requests = Channel<Unit>(Channel.CONFLATED)
    internal val notices = Channel<Notice>(Channel.BUFFERED)
    internal val state = MutableStateFlow(initial.workspace(user, "Sincronizando…"))

    init {
        scope.launch {
            state.distinctUntilChangedBy { it.tasks }.collect {
                try { Reminders.update(app, it) } catch (_: SecurityException) { message("Confira a permissão de notificações.") }
            }
        }
        scope.launch {
            for (request in requests) {
                try {
                    network.withLock { synchronize() }
                } catch (error: CancellationException) {
                    throw error
                } catch (error: Exception) {
                    if (error is ApiException && error.status == 401) {
                        withContext(Dispatchers.Main) { account.close(this@Store, true) }
                        break
                    }
                    val offline = error is IOException && error !is ApiException
                    status(if (offline) "Offline" else "Erro ao sincronizar")
                }
            }
        }
    }

    // Only the foreground maintains the SSE connection. A ready event closes the reconnect gap.
    internal suspend fun observe() = coroutineScope {
        launch(Dispatchers.IO) { Reminders.reconcileFromStorage(app) }
        launch(Dispatchers.IO) {
            try {
                val prefs = RemindersApi.fetchPushPreferences(api)
                ensureActive()
                if (prefs.dailyDigestEnabled != Reminders.isDailyDigestEnabled(app) ||
                    prefs.dailyDigestTime != Reminders.getDailyDigestTime(app)) {
                    Reminders.setDailyDigestPreferences(app, prefs.dailyDigestEnabled, prefs.dailyDigestTime)
                }
            } catch (_: IOException) {
                // On offline startup keep the last explicit choice on this device.
            }
        }
        launch {
            while (isActive) {
                sync()
                delay(if (state.value.pending > 0) 10_000L else 60_000L)
            }
        }
        var backoff = 1_000L
        while (isActive) {
            api.events().collect {
                backoff = 1_000L
                sync()
            }
            delay(backoff)
            backoff = (backoff * 2).coerceAtMost(30_000L)
        }
    }

    private fun status(text: String) = state.update { it.copy(status = text) }

    // Caller holds edits. Publish only after the complete mirror + queue were persisted atomically.
    private fun commit(next: Snapshot) {
        storage.save(user, next)
        snapshot = next
        state.value = next.workspace(user, state.value.status)
    }

    private suspend fun synchronize() {
        status("Sincronizando…")
        do {
            val before = edits.withLock { snapshot }
            val (count, rejected) = if (before.outbox.isEmpty()) Api.PushResult(0, 0) else api.push(before.outbox)
            val (delta, full) = before.pull(user, api::pull)
            edits.withLock {
                // Concurrent edits only append. Never advance the cursor from push or drop
                // unacknowledged IDs when the pull fails, even after a successful server write.
                val backfilled = before.mirror.comments == null && delta.comments != null
                if (count > 0 || backfilled || delta.cursor != before.mirror.cursor || before.mirror.cursor == 0L) {
                    commit(snapshot.reconcile(delta, count, full))
                }
            }
            if (rejected > 0) message("O servidor recusou $rejected alteração(ões). Os dados foram reconciliados.")
        } while (edits.withLock { snapshot.outbox.isNotEmpty() })
        flushImportedReminders()
        status("Ao vivo")
    }

    private suspend fun flushImportedReminders() {
        val pending = edits.withLock {
            if (snapshot.outbox.isNotEmpty()) return
            snapshot.reminders
        }
        if (pending.isEmpty()) return
        val active = state.value.tasks.filter { it.completedAt == null }.mapTo(hashSetOf()) { it.id }
        for (reminder in pending) {
            val at = Instant.parse(reminder.remindAt)
            if (reminder.taskId in active && at.isAfter(Instant.now())) {
                // Unlike a sync push, the reminders endpoint has no mutation_id. Check for a
                // previous successful request before retrying after a lost response.
                try {
                    val existing = RemindersApi.fetchTaskReminders(api, reminder.taskId)
                        .firstOrNull { Instant.parse(it.remindAt) == at }
                    val saved = existing ?: RemindersApi.createTaskReminder(api, reminder.taskId, reminder.remindAt)
                    if (saved != null) Reminders.upsertManualReminder(app, saved)
                } catch (e: ApiException) {
                    if (e.status !in listOf(400, 403, 404)) throw e
                    message("O servidor recusou um lembrete importado.")
                }
            }
            edits.withLock { commit(snapshot.copy(reminders = snapshot.reminders.drop(1))) }
        }
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    private val reminderChanges = Dispatchers.IO.limitedParallelism(1)

    internal fun setLocalReminders(enabled: Boolean) {
        scope.launch(reminderChanges) { Reminders.setLocalNotificationsEnabled(app, enabled) }
    }
    fun sync() { requests.trySend(Unit) }
    fun message(text: String) { notices.trySend(Notice(text)) }
    fun updatePreferences(value: Preferences) = account.changePreferences(value)

    private fun launchEdit(block: suspend () -> Unit) {
        scope.launch(Dispatchers.Main.immediate) {
            try {
                edits.withLock { withContext(Dispatchers.IO) { block() } }
                sync()
            } catch (_: IOException) { message("Não foi possível salvar. Confira o espaço no aparelho.") }
        }
    }

    private fun enqueue(vararg changes: Mutation) = launchEdit { commit(snapshot.copy(outbox = snapshot.outbox + changes)) }
    fun save(task: Task) = enqueue(Mutation("task.upsert", task.id, task = task))
    fun save(project: Project) = enqueue(Mutation("project.upsert", project.id, project = project))
    fun save(section: Section) = enqueue(Mutation("section.upsert", section.id, section = section))
    fun delete(project: Project) = enqueue(Mutation("project.delete", project.id))
    fun delete(section: Section) = enqueue(Mutation("section.delete", section.id))

    fun saveAll(projects: List<Project>, sections: List<Section>, tasks: List<Task>) =
        saveBatch(projects, sections, tasks, emptyList())

    fun importTodoist(plan: TodoistImportPlan) = saveBatch(plan.projects, plan.sections, plan.tasks, plan.reminders)

    private fun saveBatch(projects: List<Project>, sections: List<Section>, tasks: List<Task>,
                          reminders: List<PendingTodoistReminder>) = launchEdit {
        val known = state.value.tasks.mapTo(hashSetOf()) { it.id }
        val batch = buildList {
            addAll(snapshot.outbox)
            projects.forEach { add(Mutation("project.upsert", it.id, project = it)) }
            sections.forEach { add(Mutation("section.upsert", it.id, section = it)) }
            tasks.forEach {
                add(Mutation("task.upsert", it.id, task = it))
                if (it.completedAt != null && it.id !in known) add(Mutation("task.complete", it.id, completedAt = it.completedAt))
            }
        }
        commit(snapshot.copy(outbox = batch, reminders = snapshot.reminders + reminders))
    }

    fun delete(task: Task) {
        // Both edits run in order under the edits lock, so the undo always sees what the delete captured.
        var restore = Mutation("task.restore", task.id, restored = task)
        var reminders = emptyList<TaskReminder>()
        launchEdit {
            val view = state.value
            restore = restore.copy(restored = view.tasks.firstOrNull { it.id == task.id } ?: task,
                restoredComments = view.comments.filter { it.taskId == task.id })
            // Reminders.update drops the cached reminders of a task that left the workspace.
            reminders = Reminders.getCachedRemindersForTask(app, task.id)
            commit(snapshot.copy(outbox = snapshot.outbox + Mutation("task.delete", task.id)))
        }
        notices.trySend(Notice("Tarefa excluída") {
            launchEdit {
                commit(snapshot.copy(outbox = snapshot.outbox + restore))
                reminders.forEach { Reminders.upsertManualReminder(app, it) }
            }
        })
    }

    fun addComment(task: Task, body: String) {
        val at = Instant.now().toString()
        val comment = Comment(taskId = task.id, authorUserId = user.id, authorName = user.displayName,
            body = body, createdAt = at, updatedAt = at)
        enqueue(Mutation("comment.upsert", comment.id, comment = comment))
    }

    fun editComment(comment: Comment, body: String) = enqueue(Mutation("comment.upsert", comment.id,
        comment = comment.copy(body = body, updatedAt = Instant.now().toString())))

    fun delete(comment: Comment) = enqueue(Mutation("comment.delete", comment.id))

    fun toggle(task: Task) {
        if (task.completedAt != null) {
            enqueue(Mutation("task.reopen", task.id))
            return
        }
        enqueue(Mutation("task.complete", task.id, completedAt = Instant.now().toString()))
        if (account.preferences.value.sound) scope.launch {
            val tone = try { ToneGenerator(AudioManager.STREAM_MUSIC, 35) } catch (_: RuntimeException) { return@launch }
            try {
                tone.startTone(ToneGenerator.TONE_PROP_ACK, 140)
                delay(160)
            } finally { tone.release() }
        }
        notices.trySend(Notice("Tarefa concluída") {
            if (task.recurrence == null) enqueue(Mutation("task.reopen", task.id)) else save(task)
        })
    }

    fun resync() {
        scope.launch {
            network.withLock {
                edits.withLock { snapshot = snapshot.copy(mirror = snapshot.mirror.copy(cursor = 0)) }
            }
            sync()
        }
    }

    suspend fun replaceData(action: suspend () -> Unit) = withContext(scope.coroutineContext) {
        network.withLock {
            edits.withLock {
                check(state.value.pending == 0) { "Sincronize as alterações pendentes primeiro." }
                action()
                commit(Snapshot())
            }
        }
        sync()
    }

    fun logout() = account.close(this, false)

    internal suspend fun stop() = withContext(Dispatchers.IO) {
        job.cancelAndJoin()
        storage.forget(user, keepPending = state.value.pending > 0)
        Reminders.clear(app)
    }
}
