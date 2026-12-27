package app.feitin

import android.content.Intent
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.OpenInNew
import androidx.compose.material.icons.rounded.Backup
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.PersonAdd
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.IOException
import java.time.LocalDate

@Composable
internal fun SettingsAdminTab(
    state: Workspace,
    store: Store,
    users: List<AdminUserItem>,
    backups: List<AdminBackupItem>,
    versionInfo: AdminVersionInfo?,
    loading: Boolean,
    error: String?,
    onRefresh: () -> Unit,
    onUsersChanged: (List<AdminUserItem>) -> Unit,
    onBackupsChanged: (List<AdminBackupItem>) -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var inviteBusy by remember { mutableStateOf(false) }
    var activeInvite by remember { mutableStateOf<InviteLinkResult?>(null) }

    var resetBusyUserId by remember { mutableStateOf<String?>(null) }
    var activeReset by remember { mutableStateOf<Pair<AdminUserItem, PasswordResetResult>?>(null) }
    var userToDelete by remember { mutableStateOf<AdminUserItem?>(null) }

    var createBackupBusy by remember { mutableStateOf(false) }
    var downloadBackupBusy by remember { mutableStateOf(false) }
    var actionError by remember { mutableStateOf<String?>(null) }

    val downloadBackupLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.CreateDocument("application/x-sqlite3"),
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            downloadBackupBusy = true
            actionError = null
            try {
                withContext(Dispatchers.IO) {
                    val output = context.contentResolver.openOutputStream(uri)
                        ?: throw IOException("Não foi possível abrir o arquivo para gravação.")
                    output.use { store.api.download("/api/v1/admin/backups/download", it) }
                }
                store.message("Snapshot SQLite (.db) baixado com sucesso.")
            } catch (e: Exception) {
                val msg = formatSettingsError(e, "Falha ao baixar snapshot SQLite.")
                actionError = msg
                store.message(msg)
            } finally {
                downloadBackupBusy = false
            }
        }
    }

    fun requestInvite(inviteScope: String) {
        if (inviteBusy) return
        scope.launch {
            inviteBusy = true
            actionError = null
            try {
                val res = store.api.request(
                    path = "/api/v1/auth/invites",
                    method = "POST",
                    body = JSONObject().put("scope", inviteScope),
                )
                activeInvite = parseInviteResponse(res, BuildConfig.SERVER_URL)
            } catch (e: Exception) {
                actionError = formatSettingsError(e, "Falha ao gerar link de convite.")
            } finally {
                inviteBusy = false
            }
        }
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (error != null) {
            item(key = "admin_load_error") {
                SettingsErrorBanner(message = error)
            }
        }
        if (actionError != null) {
            item(key = "admin_action_error") {
                SettingsErrorBanner(message = actionError!!)
            }
        }

        item(key = "admin_invites") {
            SettingsSectionCard(
                title = "Convites",
                subtitle = "Gere links de cadastro com expiração automática para novos membros.",
            ) {
                OutlinedButton(
                    onClick = { requestInvite("household") },
                    enabled = !inviteBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.PersonAdd,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text("Convidar colaborador (listas compartilhadas)")
                }

                OutlinedButton(
                    onClick = { requestInvite("isolated") },
                    enabled = !inviteBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.PersonAdd,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text("Convidar novo usuário (conta independente)")
                }
            }
        }

        item(key = "admin_users") {
            SettingsSectionCard(title = "Usuários") {
                when {
                    loading && users.isEmpty() -> {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                            Text(
                                text = "Carregando usuários…",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    users.isEmpty() -> {
                        Text(
                            text = "Nenhum usuário encontrado.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    else -> {
                        users.forEachIndexed { index, user ->
                            if (index > 0) {
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                            }
                            Column(
                                modifier = Modifier.fillMaxWidth(),
                                verticalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                                        Text(
                                            text = user.displayName,
                                            style = MaterialTheme.typography.bodyMedium,
                                            fontWeight = FontWeight.Medium,
                                            color = MaterialTheme.colorScheme.onSurface,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        Text(
                                            text = user.email,
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                    Surface(
                                        shape = RoundedCornerShape(999.dp),
                                        color = MaterialTheme.colorScheme.secondary.copy(alpha = 0.18f),
                                    ) {
                                        Text(
                                            text = userRoleBadgeLabel(user.role, user.scope),
                                            style = MaterialTheme.typography.labelSmall,
                                            fontWeight = FontWeight.SemiBold,
                                            color = MaterialTheme.colorScheme.secondary,
                                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                                        )
                                    }
                                }

                                if (user.id != state.user.id) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        TextButton(
                                            enabled = resetBusyUserId == null,
                                            onClick = {
                                                scope.launch {
                                                    resetBusyUserId = user.id
                                                    actionError = null
                                                    try {
                                                        val res = store.api.request(
                                                            path = "/api/v1/admin/users/${Uri.encode(user.id)}/reset-password",
                                                            method = "POST",
                                                        )
                                                        val parsed = parsePasswordResetResponse(res, BuildConfig.SERVER_URL)
                                                        activeReset = user to parsed
                                                    } catch (e: Exception) {
                                                        actionError = formatSettingsError(e, "Falha ao gerar link de reset.")
                                                    } finally {
                                                        resetBusyUserId = null
                                                    }
                                                }
                                            },
                                        ) {
                                            if (resetBusyUserId == user.id) {
                                                CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp)
                                                Spacer(modifier = Modifier.width(6.dp))
                                            }
                                            Text("Resetar senha")
                                        }

                                        TextButton(
                                            onClick = { userToDelete = user },
                                            colors = ButtonDefaults.textButtonColors(
                                                contentColor = MaterialTheme.colorScheme.error,
                                            ),
                                        ) {
                                            Text("Excluir")
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "admin_backups") {
            SettingsSectionCard(
                title = "Backup SQLite",
                subtitle = "Snapshots online consistentes (VACUUM INTO) gerados diariamente e sob demanda.",
            ) {
                OutlinedButton(
                    onClick = {
                        scope.launch {
                            createBackupBusy = true
                            actionError = null
                            try {
                                val res = store.api.request("/api/v1/admin/backups", "POST")
                                val created = parseCreatedAdminBackup(res)
                                if (created != null) {
                                    onBackupsChanged(listOf(created) + backups.filterNot { it.filename == created.filename })
                                    store.message("Backup SQLite criado (${formatBackupSize(created.sizeBytes)}).")
                                } else {
                                    onRefresh()
                                    store.message("Backup SQLite criado.")
                                }
                            } catch (e: Exception) {
                                actionError = formatSettingsError(e, "Falha ao criar backup SQLite.")
                            } finally {
                                createBackupBusy = false
                            }
                        }
                    },
                    enabled = !createBackupBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (createBackupBusy) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                    } else {
                        Icon(
                            imageVector = Icons.Rounded.Backup,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(if (createBackupBusy) "Criando snapshot…" else "Criar backup SQLite agora")
                }

                OutlinedButton(
                    onClick = { downloadBackupLauncher.launch("feitin-${LocalDate.now()}.db") },
                    enabled = !downloadBackupBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (downloadBackupBusy) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                    } else {
                        Icon(
                            imageVector = Icons.Rounded.Download,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(if (downloadBackupBusy) "Baixando…" else "Baixar snapshot SQLite (.db)")
                }

                if (backups.isEmpty()) {
                    Text(
                        text = if (loading) "Carregando snapshots…" else "Nenhum snapshot registrado.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else {
                    backups.take(5).forEachIndexed { index, backup ->
                        if (index > 0) {
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                                Text(
                                    text = backup.filename,
                                    style = MaterialTheme.typography.bodySmall,
                                    fontWeight = FontWeight.Medium,
                                    color = MaterialTheme.colorScheme.onSurface,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = formatIsoDate(backup.createdAt),
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            Text(
                                text = formatBackupSize(backup.sizeBytes),
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }

        item(key = "admin_version") {
            SettingsSectionCard(title = "Servidor") {
                SettingsInfoRow(
                    label = "Versão atual",
                    value = versionInfo?.current ?: if (loading) "Carregando…" else "Desconhecida",
                )
                if (versionInfo != null && versionInfo.updateAvailable && versionInfo.latest.isNotBlank()) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "Nova versão ${versionInfo.latest} disponível",
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.weight(1f),
                        )
                        TextButton(
                            onClick = {
                                val intent = Intent(Intent.ACTION_VIEW, Uri.parse(versionInfo.releaseUrl))
                                context.startActivity(intent)
                            },
                        ) {
                            Text("Ver lançamento")
                            Spacer(modifier = Modifier.width(4.dp))
                            Icon(
                                imageVector = Icons.AutoMirrored.Rounded.OpenInNew,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                            )
                        }
                    }
                }
            }
        }

        if (error != null) {
            item(key = "admin_retry") {
                OutlinedButton(
                    onClick = onRefresh,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Tentar carregar novamente")
                }
            }
        }
    }

    activeInvite?.let { invite ->
        val scopeLabel = if (invite.scope == "isolated") "Conta independente" else "Colaborador"
        LinkResultSheet(
            title = "Convite gerado ($scopeLabel)",
            description = "Envie este link para criar a conta. Válido até ${formatIsoDate(invite.expiresAt)}.",
            url = invite.url,
            shareTitle = "Convite Feitin",
            onCopy = {
                copyToClipboard(
                    context = context,
                    store = store,
                    label = "Convite Feitin",
                    value = invite.url,
                    toastMessage = "Link de convite copiado.",
                )
            },
            onShare = { shareTextLink(context, "Compartilhar convite", invite.url) },
            onDismiss = { activeInvite = null },
        )
    }

    activeReset?.let { (user, reset) ->
        LinkResultSheet(
            title = "Reset de senha: ${user.displayName}",
            description = "Link de uso único válido por 24h (${user.email}). Expira em ${formatIsoDate(reset.expiresAt)}.",
            url = reset.url,
            shareTitle = "Resetar senha Feitin",
            onCopy = {
                copyToClipboard(
                    context = context,
                    store = store,
                    label = "Reset Feitin",
                    value = reset.url,
                    toastMessage = "Link de reset copiado.",
                )
            },
            onShare = { shareTextLink(context, "Compartilhar link de reset", reset.url) },
            onDismiss = { activeReset = null },
        )
    }

    userToDelete?.let { target ->
        AlertDialog(
            onDismissRequest = { userToDelete = null },
            title = { Text("Excluir usuário") },
            text = {
                Text("Excluir permanentemente a conta de ${target.displayName} (${target.email}) e todos os seus dados?")
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        val removing = target
                        userToDelete = null
                        scope.launch {
                            actionError = null
                            try {
                                store.api.request("/api/v1/admin/users/${Uri.encode(removing.id)}", "DELETE")
                                onUsersChanged(users.filterNot { it.id == removing.id })
                                store.message("Usuário ${removing.displayName} excluído.")
                            } catch (e: Exception) {
                                actionError = formatSettingsError(e, "Falha ao excluir usuário.")
                            }
                        }
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Excluir")
                }
            },
            dismissButton = {
                TextButton(onClick = { userToDelete = null }) {
                    Text("Cancelar")
                }
            },
        )
    }
}

@Composable
private fun LinkResultSheet(
    title: String,
    description: String,
    url: String,
    shareTitle: String,
    onCopy: () -> Unit,
    onShare: () -> Unit,
    onDismiss: () -> Unit,
) {
    FeitinSheet(title = title, onDismiss = onDismiss) {
        Text(
            text = description,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(12.dp),
            color = MaterialTheme.colorScheme.surface,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        ) {
            SelectionContainer {
                Text(
                    text = url,
                    style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.padding(12.dp),
                )
            }
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Button(
                onClick = onCopy,
                modifier = Modifier.weight(1f),
            ) {
                Icon(
                    imageVector = Icons.Rounded.ContentCopy,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text("Copiar")
            }
            OutlinedButton(
                onClick = onShare,
                modifier = Modifier.weight(1f),
            ) {
                Icon(
                    imageVector = Icons.Rounded.Share,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                )
                Spacer(modifier = Modifier.width(6.dp))
                Text("Compartilhar")
            }
        }
        TextButton(
            onClick = onDismiss,
            modifier = Modifier.align(Alignment.End),
        ) {
            Text("Fechar")
        }
    }
}
