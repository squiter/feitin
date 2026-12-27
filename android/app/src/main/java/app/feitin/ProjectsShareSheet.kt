package app.feitin

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ExitToApp
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.PersonAdd
import androidx.compose.material.icons.outlined.Share
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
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
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

@Composable
fun ProjectShareSheet(
    project: Project,
    state: Workspace,
    store: Store,
    onRevokedOrLeft: () -> Unit,
    onDismiss: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val isOwner = isProjectOwner(project, state.user)

    var summary by remember(project.id) { mutableStateOf<ProjectSharesSummary?>(null) }
    var isLoading by remember(project.id) { mutableStateOf(true) }
    var errorMessage by remember(project.id) { mutableStateOf<String?>(null) }
    var accessRevoked by remember(project.id) { mutableStateOf(false) }

    var emailInput by remember(project.id) { mutableStateOf("") }
    var isInviting by remember(project.id) { mutableStateOf(false) }
    var generatedOutcome by remember(project.id) { mutableStateOf<ShareProjectOutcome?>(null) }
    var copiedUrl by remember(project.id) { mutableStateOf(false) }

    var busyMemberId by remember(project.id) { mutableStateOf<String?>(null) }
    var busyInviteId by remember(project.id) { mutableStateOf<String?>(null) }
    var isLeaving by remember(project.id) { mutableStateOf(false) }

    var confirmRemoveMember by remember { mutableStateOf<ProjectShareMember?>(null) }
    var confirmLeave by remember { mutableStateOf(false) }

    suspend fun reloadShares() {
        isLoading = summary == null
        errorMessage = null
        try {
            summary = fetchProjectShares(store.api, project.id)
            accessRevoked = false
        } catch (e: Throwable) {
            if (e is ApiException && e.status == 404) {
                accessRevoked = true
                errorMessage = "Lista não encontrada ou seu acesso foi revogado."
                if (state.pending == 0) store.resync() else store.sync()
            } else {
                errorMessage = friendlyShareError(e)
            }
        } finally {
            isLoading = false
        }
    }

    fun submitInvite() {
        val trimmed = emailInput.trim().lowercase()
        if (trimmed.isEmpty() || isInviting) return
        if (trimmed == state.user.email.trim().lowercase()) {
            errorMessage = "Você não pode compartilhar uma lista com você mesmo."
            return
        }
        scope.launch {
            isInviting = true
            errorMessage = null
            copiedUrl = false
            try {
                val outcome = inviteToProject(store.api, project.id, trimmed)
                emailInput = ""
                if (outcome.kind == "account_invite" && outcome.inviteUrl != null) {
                    generatedOutcome = outcome
                    store.message("Link de convite criado")
                } else {
                    generatedOutcome = null
                    store.message("Convite enviado")
                }
                reloadShares()
            } catch (e: Throwable) {
                errorMessage = friendlyShareError(e)
            } finally {
                isInviting = false
            }
        }
    }

    LaunchedEffect(project.id) {
        reloadShares()
    }

    FeitinSheet(
        title = "Compartilhar \"${project.name}\"",
        onDismiss = {
            if (accessRevoked) onRevokedOrLeft() else onDismiss()
        },
    ) {
        if (project.isInbox) {
            Text(
                text = "A Caixa de Entrada é sempre pessoal e não pode ser compartilhada.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            return@FeitinSheet
        }

        if (isOwner && !accessRevoked) {
            Text(
                text = "Convidar por e-mail",
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(8.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                OutlinedTextField(
                    value = emailInput,
                    onValueChange = { emailInput = it },
                    modifier = Modifier.weight(1f),
                    placeholder = { Text("email@exemplo.com") },
                    singleLine = true,
                    enabled = !isInviting,
                    keyboardOptions = KeyboardOptions(
                        capitalization = KeyboardCapitalization.None,
                        autoCorrectEnabled = false,
                        keyboardType = KeyboardType.Email,
                        imeAction = ImeAction.Send,
                    ),
                    keyboardActions = KeyboardActions(onSend = { submitInvite() }),
                )
                Button(
                    onClick = { submitInvite() },
                    enabled = emailInput.trim().isNotEmpty() && !isInviting,
                ) {
                    if (isInviting) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(18.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Outlined.PersonAdd,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(6.dp))
                        Text("Convidar")
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
        }

        val outcome = generatedOutcome
        if (outcome?.inviteUrl != null) {
            val inviteUrl = outcome.inviteUrl
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(14.dp),
                color = MaterialTheme.colorScheme.surfaceVariant,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.secondary.copy(alpha = 0.35f)),
            ) {
                Column(modifier = Modifier.padding(14.dp)) {
                    Text(
                        text = "Link de convite gerado",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = "Este e-mail ainda não tem conta no Feitin. Envie este link para a pessoa criar a conta e entrar automaticamente na lista:",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(8.dp))
                    SelectionContainer {
                        Text(
                            text = inviteUrl,
                            style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                            color = MaterialTheme.colorScheme.secondary,
                        )
                    }
                    val quota = outcome.remainingQuota
                    if (quota != null) {
                        Spacer(Modifier.height(8.dp))
                        val quotaText = when {
                            quota < 0 -> "Cota de convites: ilimitada (Admin)"
                            quota == 0 -> "Você usou seu último convite de nova conta."
                            quota == 1 -> "Resta 1 convite de nova conta na sua cota."
                            else -> "Restam $quota convites de nova conta na sua cota."
                        }
                        Text(
                            text = quotaText,
                            style = MaterialTheme.typography.labelSmall,
                            color = if (quota == 0) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Spacer(Modifier.height(10.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(
                            onClick = {
                                copyTextToClipboard(context, "Link de convite Feitin", inviteUrl)
                                copiedUrl = true
                                store.message("Link copiado")
                            },
                        ) {
                            Icon(
                                imageVector = if (copiedUrl) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(Modifier.width(6.dp))
                            Text(if (copiedUrl) "Copiado" else "Copiar link")
                        }
                        Button(
                            onClick = {
                                val sendIntent = Intent(Intent.ACTION_SEND).apply {
                                    type = "text/plain"
                                    putExtra(Intent.EXTRA_TEXT, inviteUrl)
                                }
                                context.startActivity(Intent.createChooser(sendIntent, "Enviar convite"))
                            },
                        ) {
                            Icon(
                                imageVector = Icons.Outlined.Share,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(Modifier.width(6.dp))
                            Text("Enviar")
                        }
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
        }

        if (errorMessage != null) {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(12.dp),
                color = MaterialTheme.colorScheme.error.copy(alpha = 0.14f),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.4f)),
            ) {
                Text(
                    text = errorMessage.orEmpty(),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                    modifier = Modifier.padding(12.dp),
                )
            }
            Spacer(Modifier.height(12.dp))
            if (accessRevoked) {
                Button(
                    onClick = { onRevokedOrLeft() },
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Voltar para Listas")
                }
                return@FeitinSheet
            }
        }

        if (isLoading) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 20.dp),
                horizontalArrangement = Arrangement.Center,
            ) {
                CircularProgressIndicator(modifier = Modifier.size(28.dp))
            }
            return@FeitinSheet
        }

        val currentSummary = summary
        if (currentSummary != null) {
            Text(
                text = "Dono da lista",
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(6.dp))
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(12.dp),
                color = MaterialTheme.colorScheme.surfaceVariant,
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = currentSummary.owner.displayName.ifBlank { currentSummary.owner.email },
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            text = currentSummary.owner.email,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    Text(
                        text = if (currentSummary.owner.userId == state.user.id) "Você" else "Dono",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
            }

            Spacer(Modifier.height(16.dp))
            Text(
                text = "Membros (${currentSummary.members.size})",
                style = MaterialTheme.typography.labelLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(6.dp))
            if (currentSummary.members.isEmpty()) {
                Text(
                    text = "Nenhum colaborador ainda.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            } else {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    currentSummary.members.forEach { member ->
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(12.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant,
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = member.displayName.ifBlank { member.email },
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        text = member.email,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                                if (isOwner) {
                                    TextButton(
                                        onClick = { confirmRemoveMember = member },
                                        enabled = busyMemberId != member.userId,
                                        colors = ButtonDefaults.textButtonColors(
                                            contentColor = MaterialTheme.colorScheme.error,
                                        ),
                                    ) {
                                        if (busyMemberId == member.userId) {
                                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                                        } else {
                                            Text("Remover")
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            if (isOwner && currentSummary.pendingInvites.isNotEmpty()) {
                Spacer(Modifier.height(16.dp))
                Text(
                    text = "Convites pendentes (${currentSummary.pendingInvites.size})",
                    style = MaterialTheme.typography.labelLarge,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(Modifier.height(6.dp))
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    currentSummary.pendingInvites.forEach { invite ->
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(12.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant,
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = invite.inviteeEmail,
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        text = "Aguardando resposta",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                TextButton(
                                    onClick = {
                                        scope.launch {
                                            busyInviteId = invite.id
                                            errorMessage = null
                                            try {
                                                revokeProjectShareInvite(store.api, project.id, invite.id)
                                                store.message("Convite revogado")
                                                reloadShares()
                                            } catch (e: Throwable) {
                                                errorMessage = friendlyShareError(e)
                                            } finally {
                                                busyInviteId = null
                                            }
                                        }
                                    },
                                    enabled = busyInviteId != invite.id,
                                    colors = ButtonDefaults.textButtonColors(
                                        contentColor = MaterialTheme.colorScheme.error,
                                    ),
                                ) {
                                    if (busyInviteId == invite.id) {
                                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                                    } else {
                                        Text("Revogar")
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        if (!isOwner && !accessRevoked) {
            Spacer(Modifier.height(20.dp))
            OutlinedButton(
                onClick = { confirmLeave = true },
                enabled = !isLeaving,
                modifier = Modifier.fillMaxWidth(),
                colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.5f)),
            ) {
                if (isLeaving) {
                    CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                } else {
                    Icon(
                        imageVector = Icons.AutoMirrored.Outlined.ExitToApp,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text("Sair da lista")
                }
            }
        }
    }

    val memberToRemove = confirmRemoveMember
    if (memberToRemove != null) {
        AlertDialog(
            onDismissRequest = { confirmRemoveMember = null },
            title = { Text("Remover colaborador") },
            text = {
                Text(
                    "Remover ${memberToRemove.displayName.ifBlank { memberToRemove.email }} da lista \"${project.name}\"? O acesso será revogado na próxima sincronização.",
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmRemoveMember = null
                        scope.launch {
                            busyMemberId = memberToRemove.userId
                            errorMessage = null
                            try {
                                removeProjectCollaborator(store.api, project.id, memberToRemove.userId)
                                store.message("Colaborador removido")
                                store.sync()
                                reloadShares()
                            } catch (e: Throwable) {
                                errorMessage = friendlyShareError(e)
                            } finally {
                                busyMemberId = null
                            }
                        }
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Remover")
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmRemoveMember = null }) {
                    Text("Cancelar")
                }
            },
        )
    }

    if (confirmLeave) {
        AlertDialog(
            onDismissRequest = { confirmLeave = false },
            title = { Text("Sair da lista") },
            text = {
                Text("Você deixará de ver a lista \"${project.name}\" e todas as suas tarefas.")
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmLeave = false
                        scope.launch {
                            isLeaving = true
                            errorMessage = null
                            try {
                                removeProjectCollaborator(store.api, project.id, state.user.id)
                                if (state.pending == 0) store.resync() else store.sync()
                                store.message("Você saiu da lista")
                                onRevokedOrLeft()
                            } catch (e: Throwable) {
                                errorMessage = friendlyShareError(e)
                            } finally {
                                isLeaving = false
                            }
                        }
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Sair")
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmLeave = false }) {
                    Text("Cancelar")
                }
            },
        )
    }
}

private fun copyTextToClipboard(context: Context, label: String, text: String) {
    val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return
    clipboard.setPrimaryClip(ClipData.newPlainText(label, text))
}
