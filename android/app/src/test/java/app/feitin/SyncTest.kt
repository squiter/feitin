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
}
