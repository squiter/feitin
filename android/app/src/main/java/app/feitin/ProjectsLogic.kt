package app.feitin

import androidx.compose.ui.graphics.Color
import org.json.JSONArray
import org.json.JSONObject
import java.net.URLEncoder

data class ProjectColorSwatch(val hex: String, val label: String)

val PROJECT_COLOR_SWATCHES: List<ProjectColorSwatch> = listOf(
    ProjectColorSwatch("#b362ff", "Lavanda"),
    ProjectColorSwatch("#fad000", "Ouro"),
    ProjectColorSwatch("#a5ff90", "Menta"),
    ProjectColorSwatch("#9effff", "Ciano"),
    ProjectColorSwatch("#ff9d00", "Âmbar"),
    ProjectColorSwatch("#ff628c", "Coral"),
    ProjectColorSwatch("#7e8cff", "Índigo"),
    ProjectColorSwatch("#f48fb1", "Rosa"),
)

const val DEFAULT_PROJECT_COLOR_HEX = "#b362ff"
const val MAX_PROJECT_NAME_LENGTH = 100

data class ProjectShareOwner(
    val userId: String,
    val email: String,
    val displayName: String,
)

data class ProjectShareMember(
    val userId: String,
    val email: String,
    val displayName: String,
    val role: String,
    val createdAt: String,
)

data class ProjectShareInvite(
    val id: String,
    val inviteeEmail: String,
    val status: String,
    val createdAt: String,
)

data class ProjectSharesSummary(
    val owner: ProjectShareOwner,
    val members: List<ProjectShareMember>,
    val pendingInvites: List<ProjectShareInvite>,
)

data class ShareProjectOutcome(
    val kind: String,
    val invite: ProjectShareInvite? = null,
    val inviteUrl: String? = null,
    val token: String? = null,
    val expiresAt: String? = null,
    val remainingQuota: Int? = null,
)

data class IncomingProjectInvite(
    val id: String,
    val projectId: String,
    val projectName: String,
    val projectColor: String,
    val invitedByName: String,
    val invitedByEmail: String,
    val createdAt: String,
) {
    fun inviterLabel(): String = invitedByName.ifBlank { invitedByEmail }
}

fun canUseSharedProjects(user: User): Boolean =
    user.scope.isBlank() || user.scope == "household"

fun isProjectOwner(project: Project, user: User): Boolean =
    project.ownerUserId == user.id

fun canManageProject(project: Project, user: User): Boolean =
    !project.isInbox && isProjectOwner(project, user)

fun canEditProjectVisibility(project: Project, user: User): Boolean =
    canManageProject(project, user) && (canUseSharedProjects(user) || project.visibility == "shared")

fun isVisibilityRevocation(previousVisibility: String, nextVisibility: String): Boolean =
    previousVisibility == "shared" && nextVisibility == "personal"

fun validateProjectName(raw: String): String? {
    val trimmed = raw.trim()
    if (trimmed.isEmpty() || trimmed.length > MAX_PROJECT_NAME_LENGTH) return null
    return trimmed
}

fun normalizeProjectColorHex(raw: String): String {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return DEFAULT_PROJECT_COLOR_HEX
    val withHash = if (trimmed.startsWith("#")) trimmed else "#$trimmed"
    val hexDigits = withHash.substring(1)
    if ((hexDigits.length != 6 && hexDigits.length != 8) || !hexDigits.all { it in '0'..'9' || it in 'a'..'f' || it in 'A'..'F' }) {
        return DEFAULT_PROJECT_COLOR_HEX
    }
    return "#${hexDigits.lowercase()}"
}

fun parseProjectColorArgb(raw: String): Int {
    val hex = normalizeProjectColorHex(raw).substring(1)
    val value = hex.toLong(16)
    return if (hex.length == 6) {
        (0xFF000000L or value).toInt()
    } else {
        value.toInt()
    }
}

fun projectColor(raw: String): Color = Color(parseProjectColorArgb(raw))

fun encodePathSegment(segment: String): String =
    URLEncoder.encode(segment, "UTF-8").replace("+", "%20")

fun parseProjectSharesSummary(json: JSONObject): ProjectSharesSummary {
    val ownerObj = json.optJSONObject("owner") ?: JSONObject()
    val owner = ProjectShareOwner(
        userId = ownerObj.optString("user_id", ""),
        email = ownerObj.optString("email", ""),
        displayName = ownerObj.optString("display_name", "").takeIf { it != "null" }.orEmpty(),
    )

    val membersArr = json.optJSONArray("members") ?: JSONArray()
    val members = buildList(membersArr.length()) {
        for (i in 0 until membersArr.length()) {
            val obj = membersArr.optJSONObject(i) ?: continue
            add(
                ProjectShareMember(
                    userId = obj.optString("user_id", ""),
                    email = obj.optString("email", ""),
                    displayName = obj.optString("display_name", "").takeIf { it != "null" }.orEmpty(),
                    role = obj.optString("role", "editor"),
                    createdAt = obj.optString("created_at", ""),
                ),
            )
        }
    }

    val invitesArr = json.optJSONArray("pending_invites") ?: JSONArray()
    val pendingInvites = buildList(invitesArr.length()) {
        for (i in 0 until invitesArr.length()) {
            val obj = invitesArr.optJSONObject(i) ?: continue
            add(parseProjectShareInvite(obj))
        }
    }

    return ProjectSharesSummary(
        owner = owner,
        members = members,
        pendingInvites = pendingInvites,
    )
}

fun parseProjectShareInvite(obj: JSONObject): ProjectShareInvite = ProjectShareInvite(
    id = obj.optString("id", ""),
    inviteeEmail = obj.optString("invitee_email", ""),
    status = obj.optString("status", "pending"),
    createdAt = obj.optString("created_at", ""),
)

fun parseShareProjectOutcome(json: JSONObject): ShareProjectOutcome {
    val kind = json.optString("kind", "")
    val inviteObj = json.optJSONObject("invite")
    val remainingQuota = if (json.has("remaining_quota") && !json.isNull("remaining_quota")) {
        json.optInt("remaining_quota")
    } else {
        null
    }
    return ShareProjectOutcome(
        kind = kind,
        invite = inviteObj?.let(::parseProjectShareInvite),
        inviteUrl = json.optString("invite_url", "").takeIf { it.isNotBlank() && it != "null" },
        token = json.optString("token", "").takeIf { it.isNotBlank() && it != "null" },
        expiresAt = json.optString("expires_at", "").takeIf { it.isNotBlank() && it != "null" },
        remainingQuota = remainingQuota,
    )
}

fun parseIncomingProjectInvites(json: JSONObject): List<IncomingProjectInvite> {
    val arr = json.optJSONArray("invites") ?: JSONArray()
    return buildList(arr.length()) {
        for (i in 0 until arr.length()) {
            val obj = arr.optJSONObject(i) ?: continue
            add(
                IncomingProjectInvite(
                    id = obj.optString("id", ""),
                    projectId = obj.optString("project_id", ""),
                    projectName = obj.optString("project_name", ""),
                    projectColor = normalizeProjectColorHex(obj.optString("project_color", DEFAULT_PROJECT_COLOR_HEX)),
                    invitedByName = obj.optString("invited_by_name", "").takeIf { it != "null" }.orEmpty(),
                    invitedByEmail = obj.optString("invited_by_email", ""),
                    createdAt = obj.optString("created_at", ""),
                ),
            )
        }
    }
}

suspend fun fetchProjectShares(api: Api, projectId: String): ProjectSharesSummary {
    val json = api.request("/api/v1/projects/${encodePathSegment(projectId)}/shares")
    return parseProjectSharesSummary(json)
}

suspend fun inviteToProject(api: Api, projectId: String, email: String): ShareProjectOutcome {
    val body = JSONObject().put("email", email.trim().lowercase())
    val json = api.request("/api/v1/projects/${encodePathSegment(projectId)}/shares", method = "POST", body = body)
    return parseShareProjectOutcome(json)
}

suspend fun removeProjectCollaborator(api: Api, projectId: String, userId: String) {
    api.request(
        "/api/v1/projects/${encodePathSegment(projectId)}/shares/${encodePathSegment(userId)}",
        method = "DELETE",
    )
}

suspend fun revokeProjectShareInvite(api: Api, projectId: String, inviteId: String) {
    api.request(
        "/api/v1/projects/${encodePathSegment(projectId)}/share-invites/${encodePathSegment(inviteId)}",
        method = "DELETE",
    )
}

suspend fun fetchIncomingProjectInvites(api: Api): List<IncomingProjectInvite> {
    val json = api.request("/api/v1/project-invites")
    return parseIncomingProjectInvites(json)
}

suspend fun acceptIncomingProjectInvite(api: Api, inviteId: String): String {
    val json = api.request(
        "/api/v1/project-invites/${encodePathSegment(inviteId)}/accept",
        method = "POST",
        body = JSONObject(),
    )
    return json.optString("project_id", "")
}

suspend fun declineIncomingProjectInvite(api: Api, inviteId: String) {
    api.request(
        "/api/v1/project-invites/${encodePathSegment(inviteId)}/decline",
        method = "POST",
    )
}

fun friendlyShareError(error: Throwable): String = when (error) {
    is ApiException -> {
        val msg = error.message.orEmpty()
        when {
            error.status == 403 && msg.contains("quota", ignoreCase = true) ->
                "Sua cota de convites para novas contas foi esgotada."
            error.status == 403 && msg.contains("owner", ignoreCase = true) ->
                "Apenas o dono da lista pode gerenciar compartilhamentos."
            error.status == 403 && msg.contains("inbox", ignoreCase = true) ->
                "A Caixa de Entrada não pode ser compartilhada."
            error.status == 403 ->
                msg.ifBlank { "Sem permissão para acessar este compartilhamento." }
            error.status == 404 ->
                "Lista não encontrada ou seu acesso foi revogado."
            error.status == 409 && msg.contains("already a member", ignoreCase = true) ->
                "Esta pessoa já é colaboradora desta lista."
            error.status == 409 ->
                "Já existe um convite pendente para este e-mail."
            error.status == 400 && msg.contains("yourself", ignoreCase = true) ->
                "Você não pode compartilhar uma lista com você mesmo."
            error.status == 400 && msg.contains("email", ignoreCase = true) ->
                "Informe um e-mail válido."
            msg.isNotBlank() -> msg
            else -> "Erro ao processar compartilhamento (${error.status})."
        }
    }
    else -> error.message?.takeIf { it.isNotBlank() } ?: "Erro de conexão. Tente novamente."
}
