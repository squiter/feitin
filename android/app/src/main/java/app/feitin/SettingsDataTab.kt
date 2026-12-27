package app.feitin

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.DeleteForever
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Sync
import androidx.compose.material.icons.rounded.UploadFile
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException
import java.time.LocalDate

@Composable
internal fun SettingsDataTab(
    state: Workspace,
    store: Store,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var exportBusy by remember { mutableStateOf(false) }
    var restoreBusy by remember { mutableStateOf(false) }
    var clearingAccount by remember { mutableStateOf(false) }
    var dataError by remember { mutableStateOf<String?>(null) }

    var showResyncConfirm by remember { mutableStateOf(false) }
    var showClearAccountDialog by remember { mutableStateOf(false) }
    var clearConfirmText by remember { mutableStateOf("") }

    val exportLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.CreateDocument("application/json"),
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            exportBusy = true
            dataError = null
            try {
                withContext(Dispatchers.IO) {
                    val output = context.contentResolver.openOutputStream(uri)
                        ?: throw IOException("Não foi possível abrir o arquivo para gravação.")
                    output.use { store.api.download("/api/v1/account/export", it) }
                }
                store.message("Backup .json exportado com sucesso.")
            } catch (e: Exception) {
                val msg = formatSettingsError(e, "Falha ao exportar backup .json.")
                dataError = msg
                store.message(msg)
            } finally {
                exportBusy = false
            }
        }
    }

    val restoreLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            restoreBusy = true
            dataError = null
            try {
                val backupJson = withContext(Dispatchers.IO) {
                    val rawText = context.contentResolver.openInputStream(uri)?.use {
                        val limit = 8L * 1024 * 1024
                        val bytes = okio.Buffer()
                        val chunk = ByteArray(8192)
                        while (true) {
                            val n = it.read(chunk)
                            if (n == -1) break
                            require(bytes.size + n <= limit) { "O backup excede o limite de 8 MiB." }
                            bytes.write(chunk, 0, n)
                        }
                        bytes.readUtf8()
                    } ?: throw IOException("Não foi possível ler o arquivo selecionado.")
                    validateBackupJson(rawText)
                }
                var imported: AccountImportResult? = null
                store.replaceData {
                    val res = store.api.request("/api/v1/account/import", "POST", backupJson)
                    imported = parseAccountImportResult(res)
                }
                imported?.let { res ->
                    store.message("Restaurado: ${res.importedProjects} lista(s), ${res.importedTasks} tarefa(s).")
                }
            } catch (e: Exception) {
                val msg = formatSettingsError(e, "Falha ao restaurar backup .json.")
                dataError = msg
                store.message(msg)
            } finally {
                restoreBusy = false
            }
        }
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (dataError != null) {
            item(key = "data_error") {
                SettingsErrorBanner(message = dataError!!)
            }
        }

        item(key = "data_sync") {
            SettingsSectionCard(title = "Sincronização") {
                SettingsInfoRow(label = "Status", value = state.status)
                SettingsInfoRow(label = "Pendências na fila", value = state.pending.toString())

                OutlinedButton(
                    onClick = { store.sync() },
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Sync,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text("Sincronizar agora")
                }

                OutlinedButton(
                    onClick = {
                        if (state.pending > 0) {
                            showResyncConfirm = true
                        } else {
                            store.resync()
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Refresh,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text("Ressincronizar do servidor (limpar cache local)")
                }
            }
        }

        item(key = "data_backup") {
            SettingsSectionCard(
                title = "Backup & Importação",
                subtitle = "Exporte ou restaure suas listas, seções e tarefas em JSON portável, ou importe do Todoist.",
            ) {
                if (state.pending > 0) {
                    Text(
                        text = "Sincronize as ${state.pending} pendência(s) na fila antes de restaurar um backup.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }

                OutlinedButton(
                    onClick = { exportLauncher.launch("feitin-backup-${LocalDate.now()}.json") },
                    enabled = !exportBusy,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (exportBusy) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                    } else {
                        Icon(
                            imageVector = Icons.Rounded.Download,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(if (exportBusy) "Exportando…" else "Exportar meus dados (.json)")
                }

                OutlinedButton(
                    onClick = {
                        restoreLauncher.launch(
                            arrayOf("application/json", "text/plain", "application/octet-stream"),
                        )
                    },
                    enabled = !restoreBusy && !clearingAccount,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (restoreBusy) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                    } else {
                        Icon(
                            imageVector = Icons.Rounded.UploadFile,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(if (restoreBusy) "Restaurando…" else "Restaurar de backup (.json)")
                }

                TodoistImport(state = state, store = store)
            }
        }

        item(key = "data_danger") {
            SettingsSectionCard(title = "Zona de perigo") {
                Text(
                    text = "Remove todas as listas, seções, tarefas e lembretes criados pela sua conta. Sua conta e os dados de outros membros continuam intactos.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                OutlinedButton(
                    onClick = {
                        clearConfirmText = ""
                        showClearAccountDialog = true
                    },
                    enabled = !clearingAccount && !restoreBusy,
                    modifier = Modifier.fillMaxWidth(),
                    colors = ButtonDefaults.outlinedButtonColors(
                        contentColor = MaterialTheme.colorScheme.error,
                    ),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.5f)),
                ) {
                    if (clearingAccount) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.error,
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Rounded.DeleteForever,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(if (clearingAccount) "Limpando…" else "Limpar minha conta")
                }
            }
        }
    }

    if (showResyncConfirm) {
        AlertDialog(
            onDismissRequest = { showResyncConfirm = false },
            title = { Text("Ressincronizar cache local") },
            text = {
                Text("As ${state.pending} alteração(ões) pendentes serão enviadas antes de recarregar os dados do servidor. Continuar?")
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showResyncConfirm = false
                        store.resync()
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Ressincronizar")
                }
            },
            dismissButton = {
                TextButton(onClick = { showResyncConfirm = false }) {
                    Text("Cancelar")
                }
            },
        )
    }

    if (showClearAccountDialog) {
        val isConfirmed = clearConfirmText.trim().equals("LIMPAR", ignoreCase = true)
        AlertDialog(
            onDismissRequest = { if (!clearingAccount) showClearAccountDialog = false },
            title = { Text("Limpar minha conta") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(
                        "Isso vai apagar TODAS as listas, seções, tarefas e lembretes criados pela sua conta. Digite LIMPAR para confirmar:",
                    )
                    OutlinedTextField(
                        value = clearConfirmText,
                        onValueChange = { clearConfirmText = it },
                        singleLine = true,
                        placeholder = { Text("LIMPAR") },
                        keyboardOptions = KeyboardOptions(
                            capitalization = KeyboardCapitalization.Characters,
                            imeAction = ImeAction.Done,
                        ),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                TextButton(
                    enabled = isConfirmed && !clearingAccount,
                    onClick = {
                        showClearAccountDialog = false
                        scope.launch {
                            clearingAccount = true
                            dataError = null
                            try {
                                var cleared: AccountClearResult? = null
                                store.replaceData {
                                    val res = store.api.request("/api/v1/account/clear-data", "POST")
                                    cleared = parseAccountClearResult(res)
                                }
                                cleared?.let { res ->
                                    store.message(
                                        "Conta limpa: ${res.deletedTasks} tarefa(s) e ${res.deletedProjects} lista(s) removidas.",
                                    )
                                }
                            } catch (e: Exception) {
                                val msg = formatSettingsError(e, "Não foi possível limpar os dados da conta.")
                                dataError = msg
                                store.message(msg)
                            } finally {
                                clearingAccount = false
                            }
                        }
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("Limpar dados")
                }
            },
            dismissButton = {
                TextButton(onClick = { showClearAccountDialog = false }) {
                    Text("Cancelar")
                }
            },
        )
    }
}
