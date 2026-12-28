package app.feitin

import android.net.Uri
import android.os.Build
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
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.Logout
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Key
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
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
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable
internal fun SettingsSecurityTab(
    state: Workspace,
    store: Store,
    passkeys: List<PasskeyItem>,
    apiTokens: List<ApiTokenItem>,
    loading: Boolean,
    error: String?,
    onRefresh: () -> Unit,
    onPasskeysChanged: (List<PasskeyItem>) -> Unit,
    onTokensChanged: (List<ApiTokenItem>) -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var newPasskeyName by remember { mutableStateOf("") }
    var passkeyBusy by remember { mutableStateOf(false) }
    var passkeyToDelete by remember { mutableStateOf<PasskeyItem?>(null) }

    var newTokenName by remember { mutableStateOf("") }
    var tokenBusy by remember { mutableStateOf(false) }
    var createdToken by remember { mutableStateOf<Pair<String, String>?>(null) }
    var tokenToRevoke by remember { mutableStateOf<ApiTokenItem?>(null) }

    var actionError by remember { mutableStateOf<String?>(null) }
    var confirmLogoutPending by remember { mutableStateOf(false) }

    fun submitPasskey() {
        if (passkeyBusy) return
        val activity = context.findActivity()
        if (activity == null) {
            actionError = "Não foi possível obter a janela ativa para registrar a passkey."
            return
        }
        val resolvedName = newPasskeyName.trim().ifBlank {
            Build.MODEL?.takeIf { it.isNotBlank() } ?: "Android"
        }
        scope.launch {
            passkeyBusy = true
            actionError = null
            try {
                registerPasskey(activity, store.api, resolvedName)
                newPasskeyName = ""
                val refreshed = parsePasskeysResponse(store.api.request("/api/v1/auth/passkeys"))
                onPasskeysChanged(refreshed)
                store.message("Passkey \"$resolvedName\" registrada!")
            } catch (e: Exception) {
                actionError = formatSettingsError(e, "Não foi possível registrar a passkey.")
            } finally {
                passkeyBusy = false
            }
        }
    }

    fun submitToken() {
        val name = newTokenName.trim()
        if (name.isEmpty() || tokenBusy) return
        scope.launch {
            tokenBusy = true
            actionError = null
            try {
                val res = store.api.request(
                    path = "/api/v1/auth/tokens",
                    method = "POST",
                    body = JSONObject().put("name", name),
                )
                val (item, rawToken) = parseCreatedApiToken(res)
                onTokensChanged(listOf(item) + apiTokens)
                newTokenName = ""
                createdToken = item.name to rawToken
            } catch (e: Exception) {
                actionError = formatSettingsError(e, "Falha ao gerar token de API.")
            } finally {
                tokenBusy = false
            }
        }
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (error != null) {
            item(key = "security_load_error") {
                SettingsErrorBanner(message = error)
            }
        }
        if (actionError != null) {
            item(key = "security_action_error") {
                SettingsErrorBanner(message = actionError!!)
            }
        }

        item(key = "security_account") {
            SettingsSectionCard(title = "Conta") {
                SettingsInfoRow(label = "Servidor", value = BuildConfig.SERVER_URL)
                SettingsInfoRow(label = "E-mail", value = state.user.email)
                SettingsInfoRow(
                    label = "Perfil",
                    value = userRoleBadgeLabel(state.user.role, state.user.scope),
                )
            }
        }

        item(key = "security_passkeys") {
            SettingsSectionCard(
                title = "Passkeys",
                subtitle = if (Build.VERSION.SDK_INT >= 28) "Chaves de acesso do Google, 1Password, Bitwarden ou chave física."
                    else "Para cadastrar uma chave de acesso, use o Android 9 ou mais recente.",
            ) {
                if (Build.VERSION.SDK_INT >= 28) Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedTextField(
                        value = newPasskeyName,
                        onValueChange = { newPasskeyName = it },
                        modifier = Modifier.weight(1f),
                        singleLine = true,
                        placeholder = { Text("Ex: 1Password, Pixel…") },
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { submitPasskey() }),
                    )
                    Button(
                        onClick = { submitPasskey() },
                        enabled = !passkeyBusy,
                    ) {
                        if (passkeyBusy) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                                color = MaterialTheme.colorScheme.onPrimary,
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Rounded.Key,
                                contentDescription = null,
                                modifier = Modifier.size(18.dp),
                            )
                            Spacer(modifier = Modifier.width(6.dp))
                            Text("Adicionar")
                        }
                    }
                }

                when {
                    loading && passkeys.isEmpty() -> {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                            Text(
                                text = "Carregando passkeys…",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    passkeys.isEmpty() -> {
                        Text(
                            text = "Nenhuma passkey cadastrada.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    else -> {
                        passkeys.forEachIndexed { index, pk ->
                            if (index > 0) {
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = pk.name,
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = FontWeight.Medium,
                                        color = MaterialTheme.colorScheme.onSurface,
                                    )
                                    val detail = if (pk.lastUsedAt != null) {
                                        "Último uso: ${formatIsoDate(pk.lastUsedAt)}"
                                    } else {
                                        "Criada em ${formatIsoDate(pk.createdAt)} · Nunca usada"
                                    }
                                    Text(
                                        text = detail,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                IconButton(onClick = { passkeyToDelete = pk }) {
                                    Icon(
                                        imageVector = Icons.Rounded.DeleteOutline,
                                        contentDescription = "Remover passkey ${pk.name}",
                                        tint = MaterialTheme.colorScheme.error,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "security_tokens") {
            SettingsSectionCard(
                title = "Tokens de API (CLI / MCP)",
                subtitle = "Salve o token como FEITIN_TOKEN nos segredos do agente. Cole no chat só o prompt.",
            ) {
                OutlinedButton(
                    onClick = {
                        copyToClipboard(
                            context = context,
                            store = store,
                            label = "Prompt MCP do Feitin",
                            value = "Configure o servidor MCP “feitin” via Streamable HTTP em ${BuildConfig.SERVER_URL}/api/v1/mcp. " +
                                "Use o segredo FEITIN_TOKEN no cabeçalho Authorization: Bearer <token>. " +
                                "Se faltar, oriente-me a configurá-lo sem pedir o valor no chat. Valide com tools/list, sem alterar tarefas.",
                            toastMessage = "Prompt MCP copiado.",
                        )
                    },
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Icon(Icons.Rounded.ContentCopy, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(modifier = Modifier.width(6.dp))
                    Text("Copiar prompt MCP")
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedTextField(
                        value = newTokenName,
                        onValueChange = { newTokenName = it },
                        modifier = Modifier.weight(1f),
                        singleLine = true,
                        placeholder = { Text("Ex: MacBook CLI, MCP…") },
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { submitToken() }),
                    )
                    Button(
                        onClick = { submitToken() },
                        enabled = newTokenName.isNotBlank() && !tokenBusy,
                    ) {
                        if (tokenBusy) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(16.dp),
                                strokeWidth = 2.dp,
                                color = MaterialTheme.colorScheme.onPrimary,
                            )
                        } else {
                            Text("Gerar")
                        }
                    }
                }

                when {
                    loading && apiTokens.isEmpty() -> {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                            Text(
                                text = "Carregando tokens…",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    apiTokens.isEmpty() -> {
                        Text(
                            text = "Nenhum token ativo.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    else -> {
                        apiTokens.forEachIndexed { index, token ->
                            if (index > 0) {
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f))
                            }
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = token.name,
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = FontWeight.Medium,
                                        color = MaterialTheme.colorScheme.onSurface,
                                    )
                                    val detail = if (token.lastUsedAt != null) {
                                        "Último uso: ${formatIsoDate(token.lastUsedAt)}"
                                    } else {
                                        "Criado em ${formatIsoDate(token.createdAt)} · Nunca usado"
                                    }
                                    Text(
                                        text = detail,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                TextButton(
                                    onClick = { tokenToRevoke = token },
                                    colors = ButtonDefaults.textButtonColors(
                                        contentColor = MaterialTheme.colorScheme.error,
                                    ),
                                ) {
                                    Text("Revogar")
                                }
                            }
                        }
                    }
                }
            }
        }

        if (error != null) {
            item(key = "security_retry") {
                OutlinedButton(
                    onClick = onRefresh,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text("Tentar carregar novamente")
                }
            }
        }

        item(key = "security_session") {
            SettingsSectionCard(title = "Sessão") {
                OutlinedButton(
                    onClick = {
                        if (state.pending > 0) {
                            confirmLogoutPending = true
                        } else {
                            store.logout()
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    colors = ButtonDefaults.outlinedButtonColors(
                        contentColor = MaterialTheme.colorScheme.error,
                    ),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.5f)),
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Rounded.Logout,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(
                        text = "Sair da conta (${state.user.email})",
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }

    createdToken?.let { (name, rawToken) ->
        FeitinSheet(
            title = "Token gerado: $name",
            onDismiss = { createdToken = null },
        ) {
            Text(
                text = "Copie este token agora — por segurança, ele não será exibido novamente.",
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
                        text = rawToken,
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
                    onClick = {
                        copyToClipboard(
                            context = context,
                            store = store,
                            label = "Token Feitin",
                            value = rawToken,
                            toastMessage = "Token copiado para a área de transferência.",
                        )
                    },
                    modifier = Modifier.weight(1f),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.ContentCopy,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text("Copiar token")
                }
                OutlinedButton(onClick = { createdToken = null }) {
                    Text("Fechar")
                }
            }
        }
    }

    passkeyToDelete?.let { pk ->
        AlertDialog(
            onDismissRequest = { passkeyToDelete = null },
            title = { Text("Remover passkey") },
            text = { Text("Remover a passkey \"${pk.name}\"? Você não poderá mais entrar com ela.") },
            confirmButton = {
                TextButton(
                    onClick = {
                        val target = pk
                        passkeyToDelete = null
                        scope.launch {
                            actionError = null
                            try {
                                store.api.request("/api/v1/auth/passkeys/${Uri.encode(target.id)}", "DELETE")
                                onPasskeysChanged(passkeys.filterNot { it.id == target.id })
                                store.message("Passkey \"${target.name}\" removida.")
                            } catch (e: Exception) {
                                actionError = formatSettingsError(e, "Falha ao remover passkey.")
                            }
                        }
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Remover")
                }
            },
            dismissButton = {
                TextButton(onClick = { passkeyToDelete = null }) {
                    Text("Cancelar")
                }
            },
        )
    }

    tokenToRevoke?.let { tok ->
        AlertDialog(
            onDismissRequest = { tokenToRevoke = null },
            title = { Text("Revogar token") },
            text = {
                Text("Revogar o token \"${tok.name}\"? Qualquer CLI ou servidor MCP usando este token perderá acesso imediatamente.")
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        val target = tok
                        tokenToRevoke = null
                        scope.launch {
                            actionError = null
                            try {
                                store.api.request("/api/v1/auth/tokens/${Uri.encode(target.id)}", "DELETE")
                                onTokensChanged(apiTokens.filterNot { it.id == target.id })
                                store.message("Token \"${target.name}\" revogado.")
                            } catch (e: Exception) {
                                actionError = formatSettingsError(e, "Falha ao revogar token.")
                            }
                        }
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Revogar")
                }
            },
            dismissButton = {
                TextButton(onClick = { tokenToRevoke = null }) {
                    Text("Cancelar")
                }
            },
        )
    }

    if (confirmLogoutPending) {
        AlertDialog(
            onDismissRequest = { confirmLogoutPending = false },
            title = { Text("Alterações pendentes") },
            text = {
                Text("Há ${state.pending} alteração(ões) neste aparelho. Elas serão sincronizadas quando você voltar a entrar nesta conta. Sair agora?")
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmLogoutPending = false
                        store.logout()
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Sair mesmo assim")
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmLogoutPending = false }) {
                    Text("Cancelar")
                }
            },
        )
    }
}
