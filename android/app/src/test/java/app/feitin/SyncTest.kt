package app.feitin

import kotlinx.coroutines.runBlocking
import kotlinx.serialization.encodeToString
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class SyncTest {
    private val user = User("user", "user@example.com", "User", "member")
    private val project = Project("p", user.id, "Casa")
    private val item = Task("t", project.id, "Café", dueDate = "2028-01-31")
    private val mirror = Delta(5, listOf(project), tasks = listOf(item))
    private fun edit(task: Task) = Mutation("task.upsert", task.id, task = task)

    @Test fun inFlightPullPreservesConcurrentEditsAndSurvivesRestart() {
        val first = edit(item.copy(title = "A"))
        val next = edit(item.copy(title = "B"))
        val snapshot = Snapshot(mirror, listOf(first, next))
        val restored = codec.decodeFromString<Snapshot>(codec.encodeToString(snapshot))
        val after = restored.reconcile(Delta(6, tasks = listOf(item.copy(title = "A"))), 1, false)
        assertEquals(next.mutationId, after.outbox.single().wire().getString("mutation_id"))
        assertEquals("B", after.workspace(user, "Offline").tasks.single().title)
        // The second edit was rejected. Acknowledging it must restore the last accepted value.
        assertEquals("A", after.reconcile(Delta(6), 1, false).workspace(user, "").tasks.single().title)
    }

    @Test fun revocationTombstoneAndCursorResetEvictStaleRows() {
        val section = Section("s", "p", "Compras")
        val cached = Snapshot(mirror.copy(sections = listOf(section), tasks = listOf(item.copy(sectionId = "s"))))
        val revocation = codec.decodeFromString<Delta>("""{"cursor":6,"revoked_project_ids":["p"]}""")
        val revoked = cached.reconcile(revocation, 0, false).mirror
        assertTrue(revoked.projects.isEmpty() && revoked.tasks.isEmpty() && revoked.sections.isEmpty())
        val removed = cached.reconcile(Delta(6, sections = listOf(section.copy(deletedAt = "now"))), 0, false)
        assertNull(removed.mirror.tasks.single().sectionId)
        assertTrue(removed.reconcile(Delta(7, tasks = listOf(item.copy(deletedAt = "now"))), 0, false).mirror.tasks.isEmpty())
        val reset = cached.reconcile(Delta(1, listOf(project.copy(id = "new"))), 0, true)
        assertEquals("new", reset.mirror.projects.single().id)
        assertTrue(reset.mirror.tasks.isEmpty())
    }

    @Test fun editsClearTimeWithoutRemovingDateAndExplicitlyClearOtherFields() {
        val wire = edit(item).wire()
        assertEquals("2028-01-31", wire.getString("due_date"))
        assertEquals("", wire.getString("due_time"))
        assertTrue(wire.getBoolean("clear_section") && wire.getBoolean("clear_deadline") && wire.getBoolean("clear_recurrence"))
        assertEquals(0, wire.getJSONArray("labels").length())
    }

    @Test fun recurrenceMatchesUtcMonthEndWeekdaysAndCompletionRelativeRules() {
        val at = "2028-02-03T00:00:00Z"
        val monthly = item.copy(recurrence = Recurrence(unit = "month", dayOfMonth = 31))
        assertEquals("2028-02-29", monthly.complete(at).dueDate)
        assertEquals("2028-03-31", monthly.complete("2028-02-29T19:00:00Z").dueDate)
        val biweekly = item.copy(recurrence = Recurrence(unit = "week", interval = 2, weekdays = listOf(1, 3)))
        assertEquals("2028-02-14", biweekly.complete(at).dueDate)
        assertEquals("2028-02-05", item.copy(recurrence = Recurrence("after_completion", "day", 2)).complete(at).dueDate)
    }

    @Test fun largeUtf8PushFitsServerLimitAndKeepsSameIdsOnRetry() = runBlocking {
        MockWebServer().use { server ->
            server.dispatcher = object : okhttp3.mockwebserver.Dispatcher() {
                override fun dispatch(request: okhttp3.mockwebserver.RecordedRequest): MockResponse {
                    val batch = JSONObject(request.body.clone().readUtf8()).getJSONArray("mutations")
                    val results = org.json.JSONArray()
                    for (i in 0 until batch.length()) results.put(JSONObject().put("status", "already_applied")
                        .put("mutation_id", batch.getJSONObject(i).getString("mutation_id")))
                    return MockResponse().setBody(JSONObject().put("results", results).toString())
                }
            }
            val api = Api("synthetic", server.url("/").toString().trimEnd('/'))
            val queue = List(120) { edit(item.copy(id = it.toString(), description = "á".repeat(4000))) }
            val result = api.push(queue)
            assertTrue(result.count in 1..8)
            assertEquals(0, result.rejected)
            api.push(queue)
            val first = server.takeRequest()
            assertTrue(first.bodySize <= 65536)
            assertEquals(first.body.readUtf8(), server.takeRequest().body.readUtf8())
            assertEquals(100, api.push(List(102) { edit(item) }).count)
        }
    }

    private val at = "2028-01-01T10:00:00Z"
    private val note = Comment("c", item.id, user.id, user.displayName, "Olá", at, at)
    private fun comment(value: Comment) = Mutation("comment.upsert", value.id, comment = value)
    private fun Snapshot.restart() = codec.decodeFromString<Snapshot>(codec.encodeToString(this))

    @Test fun releasedCacheKeepsOutboxAndBackfillsFromZeroUntilCommentsArrive() = runBlocking {
        val released = codec.decodeFromString<Snapshot>("""{"mirror":{"cursor":5,
            "projects":[{"id":"p","owner_user_id":"user","name":"Casa"}],"sections":[],
            "tasks":[{"id":"t","project_id":"p","title":"Café"}],"revoked_project_ids":[]},
            "outbox":[{"type":"task.upsert","entity_id":"t","mutation_id":"m",
            "task":{"id":"t","project_id":"p","title":"Offline"}}],"reminders":[]}""")
        val asked = mutableListOf<Long>()
        val older = released.pull(user) { asked += it; Delta(5) }
        assertFalse(older.full)
        val waiting = released.reconcile(older.delta, 0, older.full).restart()
        assertEquals("m", waiting.outbox.single().mutationId)
        assertEquals("Offline", waiting.workspace(user, "").tasks.single().title)

        val pulled = waiting.pull(user) {
            asked += it
            codec.decodeFromString<Delta>("""{"cursor":5,"tasks":[{"id":"t","project_id":"p","title":"Café",
                "code":"FED-01"}],"comments":[{"id":"c","task_id":"t","author_user_id":null,"author_name":"Ana",
                "body":"Oi","created_at":"$at","updated_at":"$at","deleted_at":null}]}""")
        }
        val loaded = waiting.reconcile(pulled.delta, 0, pulled.full).restart()
        assertEquals("Oi", loaded.workspace(user, "").comments.single().body)
        // The queued edit predates the code and must not hide it.
        assertEquals("FED-01", loaded.workspace(user, "").tasks.single().code)
        assertFalse(loaded.outbox.single().wire().has("code"))
        loaded.pull(user) { asked += it; Delta(5) }
        assertEquals(listOf(0L, 0L, 5L), asked)
    }

    @Test fun backfillAgainstARestoredServerStillReplacesTheMirror() = runBlocking {
        val asked = mutableListOf<Long>()
        val pull = Snapshot(mirror).pull(user) { asked += it; Delta(2, comments = emptyList()) }
        assertTrue(pull.full)
        assertEquals(listOf(0L), asked)
    }

    @Test fun pendingCommentChangesShowOfflineSurviveRestartAndWinOverPulls() {
        val empty = Snapshot(mirror.copy(comments = emptyList()))
        val created = empty.copy(outbox = listOf(comment(note))).restart()
        assertEquals("Olá", created.workspace(user, "").comments.single().body)
        val wire = created.outbox.single().wire()
        assertEquals("comment.upsert", wire.getString("type"))
        assertEquals("c", wire.getString("entity_id"))
        assertEquals("t", wire.getString("task_id"))
        assertEquals("Olá", wire.getString("body"))
        assertEquals(empty.workspace(user, "").tasks, created.workspace(user, "").tasks)

        val edit = comment(note.copy(body = "Editado", updatedAt = "2028-01-02T10:00:00Z"))
        val edited = Snapshot(mirror.copy(comments = listOf(note)), listOf(edit)).restart()
        val pulled = edited.reconcile(Delta(6, comments = listOf(note.copy(body = "Servidor"))), 0, false)
        assertEquals("Editado", pulled.workspace(user, "").comments.single().body)
        assertEquals("Servidor", pulled.reconcile(Delta(6), 1, false).workspace(user, "").comments.single().body)

        val deleted = pulled.copy(outbox = listOf(Mutation("comment.delete", note.id))).restart()
        assertTrue(deleted.reconcile(Delta(7, comments = listOf(note)), 0, false).workspace(user, "").comments.isEmpty())
        val tombstone = Delta(7, comments = listOf(note.copy(deletedAt = at)))
        assertTrue(pulled.reconcile(tombstone, 1, false).mirror.comments!!.isEmpty())
    }

    @Test fun undoRestoresTheSameTaskWithCodeAndCommentsBeforeAndAfterTheDeleteIsPushed() {
        val coded = item.copy(code = "FED-01")
        val cached = Snapshot(mirror.copy(tasks = listOf(coded), comments = listOf(note)))
        val delete = Mutation("task.delete", item.id)
        val restore = Mutation("task.restore", item.id, restored = coded, restoredComments = listOf(note))
        val wire = restore.wire()
        assertEquals(setOf("mutation_id", "entity_id", "type"), wire.keys().asSequence().toSet())
        assertEquals("t", wire.getString("entity_id"))

        // Both still queued: applied in order.
        val queued = cached.copy(outbox = listOf(delete, restore)).restart().workspace(user, "")
        assertEquals(listOf(coded), queued.tasks)
        assertEquals(listOf(note), queued.comments)

        // Delete already acknowledged and pulled: the mirror has neither task nor comments.
        val gone = cached.copy(outbox = listOf(delete))
            .reconcile(Delta(6, tasks = listOf(coded.copy(deletedAt = at))), 1, false)
        assertTrue(gone.mirror.tasks.isEmpty() && gone.mirror.comments!!.isEmpty())
        val undone = gone.copy(outbox = listOf(restore)).restart().workspace(user, "")
        assertEquals(listOf(coded), undone.tasks)
        assertEquals(listOf(note), undone.comments)
    }

    @Test fun revocationAndCursorResetEvictComments() {
        val cached = Snapshot(mirror.copy(comments = listOf(note)), listOf(comment(note.copy(id = "queued"))))
        val revoked = cached.reconcile(Delta(6, revokedProjectIds = listOf("p")), 0, false)
        assertTrue(revoked.mirror.comments!!.isEmpty())
        assertTrue(revoked.workspace(user, "").comments.isEmpty())
        assertTrue(cached.reconcile(Delta(1, listOf(project), comments = emptyList()), 1, true).mirror.comments!!.isEmpty())
        assertNull(cached.reconcile(Delta(1), 1, true).mirror.comments)
    }
}
