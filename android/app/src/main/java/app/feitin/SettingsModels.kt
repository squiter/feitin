package app.feitin

import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject
import java.util.Locale

enum class SettingsTab(val label: String) {
    GENERAL("Geral"),
    SECURITY("Segurança"),
    DATA("Dados"),
    ADMIN("Admin"),
}

data class PasskeyItem(
    val id: String,
    val name: String,
    val createdAt: String,
    val lastUsedAt: String? = null,
)

data class ApiTokenItem(
    val id: String,
    val name: String,
    val createdAt: String,
    val lastUsedAt: String? = null,
)

data class AdminUserItem(
    val id: String,
    val email: String,
    val displayName: String,
    val role: String,
    val scope: String,
    val createdAt: String,
)

data class AdminBackupItem(
    val filename: String,
    val sizeBytes: Long,
    val createdAt: String,
)

data class AdminVersionInfo(
    val current: String,
    val latest: String,
    val updateAvailable: Boolean,
    val releaseUrl: String,
)

data class InviteLinkResult(
    val id: String,
    val token: String,
    val scope: String,
    val expiresAt: String,
    val url: String,
)

data class PasswordResetResult(
    val id: String,
    val token: String,
    val expiresAt: String,
    val url: String,
)

data class AccountImportResult(
    val importedProjects: Int,
    val importedSections: Int,
    val importedTasks: Int,
    val skippedProjects: Int,
    val skippedTasks: Int,
)

data class AccountClearResult(
    val deletedProjects: Int,
    val deletedSections: Int,
    val deletedTasks: Int,
)

internal fun visibleSettingsTabs(role: String): List<SettingsTab> =
    if (role == "admin") {
        SettingsTab.entries
    } else {
        listOf(SettingsTab.GENERAL, SettingsTab.SECURITY, SettingsTab.DATA)
    }

internal fun JSONObject.optNullableString(key: String): String? {
    if (!has(key) || isNull(key)) return null
    val value = optString(key, "").trim()
    return value.takeIf { it.isNotEmpty() && !it.equals("null", ignoreCase = true) }
}

internal fun parsePasskeysResponse(json: JSONObject): List<PasskeyItem> {
    val array = json.optJSONArray("passkeys") ?: return emptyList()
    return buildList(array.length()) {
        for (i in 0 until array.length()) {
            val item = array.optJSONObject(i) ?: continue
            val id = item.optNullableString("id") ?: continue
            add(
                PasskeyItem(
                    id = id,
                    name = item.optNullableString("name") ?: "Passkey",
                    createdAt = item.optNullableString("created_at") ?: "",
                    lastUsedAt = item.optNullableString("last_used_at"),
                ),
            )
        }
    }
}

internal fun parseApiTokensResponse(json: JSONObject): List<ApiTokenItem> {
    val array = json.optJSONArray("tokens") ?: return emptyList()
    return buildList(array.length()) {
        for (i in 0 until array.length()) {
            val item = array.optJSONObject(i) ?: continue
            parseApiTokenObject(item)?.let(::add)
        }
    }
}

internal fun parseCreatedApiToken(json: JSONObject): Pair<ApiTokenItem, String> {
    val tokenObj = json.optJSONObject("token")
        ?: throw IllegalArgumentException("Resposta inválida ao gerar token.")
    val item = parseApiTokenObject(tokenObj)
        ?: throw IllegalArgumentException("Token inválido na resposta do servidor.")
    val rawToken = json.optNullableString("raw_token")
        ?: throw IllegalArgumentException("Token bruto ausente na resposta do servidor.")
    return item to rawToken
}

private fun parseApiTokenObject(item: JSONObject): ApiTokenItem? {
    val id = item.optNullableString("id") ?: return null
    return ApiTokenItem(
        id = id,
        name = item.optNullableString("name") ?: "Token",
        createdAt = item.optNullableString("created_at") ?: "",
        lastUsedAt = item.optNullableString("last_used_at"),
    )
}

internal fun parseAdminUsersResponse(json: JSONObject): List<AdminUserItem> {
    val array = json.optJSONArray("users") ?: return emptyList()
    return buildList(array.length()) {
        for (i in 0 until array.length()) {
            val item = array.optJSONObject(i) ?: continue
            val id = item.optNullableString("id") ?: continue
            val email = item.optNullableString("email") ?: ""
            add(
                AdminUserItem(
                    id = id,
                    email = email,
                    displayName = item.optNullableString("display_name") ?: email,
                    role = item.optNullableString("role") ?: "member",
                    scope = item.optNullableString("scope") ?: "household",
                    createdAt = item.optNullableString("created_at") ?: "",
                ),
            )
        }
    }
}

internal fun parseAdminBackupsResponse(json: JSONObject): List<AdminBackupItem> {
    val array = json.optJSONArray("backups") ?: return emptyList()
    return buildList(array.length()) {
        for (i in 0 until array.length()) {
            val item = array.optJSONObject(i) ?: continue
            parseAdminBackupObject(item)?.let(::add)
        }
    }
}

internal fun parseCreatedAdminBackup(json: JSONObject): AdminBackupItem? {
    val obj = json.optJSONObject("backup") ?: json
    return parseAdminBackupObject(obj)
}

private fun parseAdminBackupObject(item: JSONObject): AdminBackupItem? {
    val filename = item.optNullableString("filename") ?: return null
    return AdminBackupItem(
        filename = filename,
        sizeBytes = item.optLong("size_bytes", 0L).coerceAtLeast(0L),
        createdAt = item.optNullableString("created_at") ?: "",
    )
}

internal fun parseAdminVersionResponse(json: JSONObject): AdminVersionInfo =
    AdminVersionInfo(
        current = json.optNullableString("current") ?: "dev",
        latest = json.optNullableString("latest") ?: "",
        updateAvailable = json.optBoolean("update_available", false),
        releaseUrl = json.optNullableString("release_url") ?: "https://github.com/squiter/feitin/releases",
    )

internal fun buildInviteUrl(serverUrl: String, token: String): String =
    "${serverUrl.trimEnd('/')}/?invite=$token"

internal fun buildResetUrl(serverUrl: String, token: String): String =
    "${serverUrl.trimEnd('/')}/?reset=$token"

internal fun parseInviteResponse(json: JSONObject, serverUrl: String): InviteLinkResult {
    val token = json.optNullableString("token")
        ?: throw IllegalArgumentException("Convite sem token na resposta.")
    return InviteLinkResult(
        id = json.optNullableString("id") ?: "",
        token = token,
        scope = json.optNullableString("scope") ?: "isolated",
        expiresAt = json.optNullableString("expires_at") ?: "",
        url = buildInviteUrl(serverUrl, token),
    )
}

internal fun parsePasswordResetResponse(json: JSONObject, serverUrl: String): PasswordResetResult {
    val token = json.optNullableString("token")
        ?: throw IllegalArgumentException("Link de reset sem token na resposta.")
    return PasswordResetResult(
        id = json.optNullableString("id") ?: "",
        token = token,
        expiresAt = json.optNullableString("expires_at") ?: "",
        url = buildResetUrl(serverUrl, token),
    )
}

internal fun parseAccountImportResult(json: JSONObject): AccountImportResult =
    AccountImportResult(
        importedProjects = json.optInt("imported_projects", 0),
        importedSections = json.optInt("imported_sections", 0),
        importedTasks = json.optInt("imported_tasks", 0),
        skippedProjects = json.optInt("skipped_projects", 0),
        skippedTasks = json.optInt("skipped_tasks", 0),
    )

internal fun accountImportMessage(result: AccountImportResult): String {
    val restored = "Restaurado: ${result.importedProjects} lista(s), ${result.importedTasks} tarefa(s)."
    if (result.skippedProjects + result.skippedTasks == 0) return restored
    return "$restored Já existiam: ${result.skippedProjects} lista(s), ${result.skippedTasks} tarefa(s)."
}

internal fun parseAccountClearResult(json: JSONObject): AccountClearResult =
    AccountClearResult(
        deletedProjects = json.optInt("deleted_projects", 0),
        deletedSections = json.optInt("deleted_sections", 0),
        deletedTasks = json.optInt("deleted_tasks", 0),
    )

internal fun validateBackupJson(rawText: String): JSONObject {
    val trimmed = rawText.trim()
    if (trimmed.isEmpty()) {
        throw IllegalArgumentException("O arquivo de backup está vazio.")
    }
    val json = try {
        JSONObject(trimmed)
    } catch (_: JSONException) {
        throw IllegalArgumentException("Arquivo JSON inválido.")
    }
    if (!json.has("schema_version") || json.optInt("schema_version", -1) != 1) {
        throw IllegalArgumentException("Versão de backup não suportada (esperado schema_version = 1).")
    }
    val hasValidCollections = (json.opt("projects") is JSONArray) &&
        (json.opt("sections") is JSONArray) &&
        (json.opt("tasks") is JSONArray)
    if (!hasValidCollections) {
        throw IllegalArgumentException("Backup inválido: campos projects, sections e tasks são obrigatórios.")
    }
    return json
}

internal fun formatBackupSize(bytes: Long): String = when {
    bytes < 1024 -> "$bytes B"
    bytes < 1024 * 1024 -> "${(bytes / 1024.0).toInt().coerceAtLeast(1)} KB"
    else -> String.format(Locale.US, "%.1f MB", bytes / (1024.0 * 1024.0))
}

internal fun formatIsoDate(isoTimestamp: String?): String {
    val raw = isoTimestamp?.trim()?.takeIf { it.isNotEmpty() } ?: return ""
    val datePart = raw.take(10)
    val parts = datePart.split("-")
    return if (parts.size == 3 && parts[0].length == 4 && parts[1].length == 2 && parts[2].length == 2) {
        "${parts[2]}/${parts[1]}/${parts[0]}"
    } else {
        datePart
    }
}

internal fun userRoleBadgeLabel(role: String, scope: String): String = when {
    role == "admin" -> "Admin"
    scope == "isolated" -> "Independente"
    else -> "Colaborador"
}

internal fun formatSettingsError(error: Throwable, fallback: String): String = when (error) {
    is ApiException -> error.message?.takeIf { it.isNotBlank() } ?: "$fallback (HTTP ${error.status})"
    else -> error.message?.takeIf { it.isNotBlank() } ?: fallback
}
