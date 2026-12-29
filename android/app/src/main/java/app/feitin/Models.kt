package app.feitin

import kotlinx.serialization.Serializable
import java.util.UUID

fun newId(): String = UUID.randomUUID().toString()

@Serializable
data class User(val id: String, val email: String, val displayName: String, val role: String, val scope: String = "household")

@Serializable
data class Project(
    val id: String = newId(), val ownerUserId: String, val name: String,
    val visibility: String = "personal", val isInbox: Boolean = false, val color: String = "#b362ff",
    val sortOrder: Int = 0, val deletedAt: String? = null,
)

@Serializable
data class Section(
    val id: String = newId(), val projectId: String, val name: String,
    val sortOrder: Int = 0, val deletedAt: String? = null,
)

@Serializable
data class Recurrence(
    val mode: String = "fixed", val unit: String, val interval: Int = 1,
    val dayOfMonth: Int? = null, val weekdays: List<Int>? = null,
)

@Serializable
data class Task(
    val id: String = newId(), val projectId: String, val title: String,
    val sectionId: String? = null, val description: String = "", val priority: Int = 4,
    val labels: List<String> = emptyList(), val dueDate: String? = null, val dueTime: String? = null,
    val deadlineDate: String? = null, val recurrence: Recurrence? = null,
    val completedAt: String? = null, val sortOrder: Int = 0, val deletedAt: String? = null,
    // Assigned by the server and never sent back; absent until the first pull after creation.
    val code: String? = null,
)

@Serializable
data class Comment(
    val id: String = newId(), val taskId: String, val authorUserId: String? = null,
    val authorName: String = "", val body: String, val createdAt: String, val updatedAt: String,
    val deletedAt: String? = null,
)

data class Workspace(
    val user: User,
    val projects: List<Project> = emptyList(), val sections: List<Section> = emptyList(),
    val tasks: List<Task> = emptyList(), val pending: Int = 0, val status: String = "Sincronizando…",
    val comments: List<Comment> = emptyList(),
)

data class Preferences(val theme: String = "dark", val sound: Boolean = true)
