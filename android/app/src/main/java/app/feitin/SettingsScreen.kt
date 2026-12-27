package app.feitin

import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.ContextWrapper
import android.content.Intent
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Sync
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch

@Composable
fun SettingsScreen(state: Workspace, store: Store, preferences: Preferences) {
    val tabs = remember(state.user.role) { visibleSettingsTabs(state.user.role) }
    var selectedTabName by rememberSaveable { mutableStateOf(SettingsTab.GENERAL.name) }
    val selectedTab = remember(selectedTabName, tabs) {
        tabs.firstOrNull { it.name == selectedTabName } ?: SettingsTab.GENERAL
    }

    val scope = rememberCoroutineScope()

    // Segurança state
    var passkeys by remember(state.user.id) { mutableStateOf<List<PasskeyItem>>(emptyList()) }
    var apiTokens by remember(state.user.id) { mutableStateOf<List<ApiTokenItem>>(emptyList()) }
    var securityLoading by remember(state.user.id) { mutableStateOf(false) }
    var securityError by remember(state.user.id) { mutableStateOf<String?>(null) }

    // Admin state
    var adminUsers by remember(state.user.id) { mutableStateOf<List<AdminUserItem>>(emptyList()) }
    var adminBackups by remember(state.user.id) { mutableStateOf<List<AdminBackupItem>>(emptyList()) }
    var versionInfo by remember(state.user.id) { mutableStateOf<AdminVersionInfo?>(null) }
    var adminLoading by remember(state.user.id) { mutableStateOf(false) }
    var adminError by remember(state.user.id) { mutableStateOf<String?>(null) }

    suspend fun refreshSecurityData() {
        securityLoading = true
        securityError = null
        try {
            coroutineScope {
                val pkDeferred = async { parsePasskeysResponse(store.api.request("/api/v1/auth/passkeys")) }
                val tokDeferred = async { parseApiTokensResponse(store.api.request("/api/v1/auth/tokens")) }
                passkeys = pkDeferred.await()
                apiTokens = tokDeferred.await()
            }
        } catch (e: Exception) {
            securityError = formatSettingsError(e, "Não foi possível carregar dados de segurança.")
        } finally {
            securityLoading = false
        }
    }

    suspend fun refreshAdminData() {
        if (state.user.role != "admin") return
        adminLoading = true
        adminError = null
        try {
            coroutineScope {
                val usersDeferred = async { parseAdminUsersResponse(store.api.request("/api/v1/admin/users")) }
                val backupsDeferred = async { parseAdminBackupsResponse(store.api.request("/api/v1/admin/backups")) }
                val versionDeferred = async {
                    runCatching { parseAdminVersionResponse(store.api.request("/api/v1/admin/version")) }.getOrNull()
                }
                adminUsers = usersDeferred.await()
                adminBackups = backupsDeferred.await()
                versionInfo = versionDeferred.await() ?: versionInfo
            }
        } catch (e: Exception) {
            adminError = formatSettingsError(e, "Não foi possível carregar dados administrativos.")
        } finally {
            adminLoading = false
        }
    }

    LaunchedEffect(selectedTab, state.user.id) {
        when (selectedTab) {
            SettingsTab.SECURITY -> refreshSecurityData()
            SettingsTab.ADMIN -> refreshAdminData()
            else -> Unit
        }
    }

    Column(modifier = Modifier.fillMaxSize()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "Ajustes",
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                Text(
                    text = "${state.user.displayName} · ${state.status}",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            IconButton(onClick = { store.sync() }) {
                BadgedBox(
                    badge = {
                        if (state.pending > 0) {
                            Badge { Text(state.pending.toString()) }
                        }
                    },
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Sync,
                        contentDescription = "Sincronizar agora",
                        tint = MaterialTheme.colorScheme.primary,
                    )
                }
            }
        }

        SettingsTabBar(
            tabs = tabs,
            selectedTab = selectedTab,
            onSelect = { selectedTabName = it.name },
            modifier = Modifier.padding(horizontal = 16.dp),
        )

        Spacer(modifier = Modifier.height(8.dp))

        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            when (selectedTab) {
                SettingsTab.GENERAL -> SettingsGeneralTab(
                    state = state,
                    store = store,
                    preferences = preferences,
                )
                SettingsTab.SECURITY -> SettingsSecurityTab(
                    state = state,
                    store = store,
                    passkeys = passkeys,
                    apiTokens = apiTokens,
                    loading = securityLoading,
                    error = securityError,
                    onRefresh = { scope.launch { refreshSecurityData() } },
                    onPasskeysChanged = { passkeys = it },
                    onTokensChanged = { apiTokens = it },
                )
                SettingsTab.DATA -> SettingsDataTab(
                    state = state,
                    store = store,
                )
                SettingsTab.ADMIN -> SettingsAdminTab(
                    state = state,
                    store = store,
                    users = adminUsers,
                    backups = adminBackups,
                    versionInfo = versionInfo,
                    loading = adminLoading,
                    error = adminError,
                    onRefresh = { scope.launch { refreshAdminData() } },
                    onUsersChanged = { adminUsers = it },
                    onBackupsChanged = { adminBackups = it },
                )
            }
        }
    }
}

@Composable
private fun SettingsTabBar(
    tabs: List<SettingsTab>,
    selectedTab: SettingsTab,
    onSelect: (SettingsTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.85f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(4.dp),
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            tabs.forEach { tab ->
                val isSelected = tab == selectedTab
                Surface(
                    modifier = Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(10.dp))
                        .semantics {
                            role = Role.Tab
                            selected = isSelected
                        }
                        .clickable { onSelect(tab) },
                    shape = RoundedCornerShape(10.dp),
                    color = if (isSelected) {
                        MaterialTheme.colorScheme.primary
                    } else {
                        MaterialTheme.colorScheme.surface.copy(alpha = 0f)
                    },
                ) {
                    Box(
                        modifier = Modifier.padding(vertical = 8.dp, horizontal = 4.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = tab.label,
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Medium,
                            color = if (isSelected) {
                                MaterialTheme.colorScheme.onPrimary
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
    }
}

@Composable
internal fun SettingsSectionCard(
    title: String,
    subtitle: String? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(
            containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.92f),
        ),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    text = title,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            content()
        }
    }
}

@Composable
internal fun SettingsInfoRow(label: String, value: String) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(end = 12.dp),
        )
        Text(
            text = value,
            style = MaterialTheme.typography.bodyMedium,
            fontWeight = FontWeight.Medium,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
internal fun SettingsErrorBanner(message: String) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(12.dp),
        color = MaterialTheme.colorScheme.error.copy(alpha = 0.14f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.35f)),
    ) {
        Text(
            text = message,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.error,
            modifier = Modifier.padding(12.dp),
        )
    }
}

internal fun copyToClipboard(context: Context, store: Store, label: String, value: String, toastMessage: String) {
    val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
    clipboard?.setPrimaryClip(ClipData.newPlainText(label, value))
    store.message(toastMessage)
}

internal fun shareTextLink(context: Context, title: String, url: String) {
    val sendIntent = Intent(Intent.ACTION_SEND).apply {
        type = "text/plain"
        putExtra(Intent.EXTRA_TEXT, url)
    }
    context.startActivity(Intent.createChooser(sendIntent, title))
}

internal tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}
