package app.feitin

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

private val THEME_OPTIONS = listOf(
    "dark" to "Lavanda",
    "light" to "Ametista",
    "system" to "Sistema",
)

@Composable
internal fun SettingsGeneralTab(
    state: Workspace,
    store: Store,
    preferences: Preferences,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "general_appearance") {
            SettingsSectionCard(title = "Aparência") {
                Text(
                    text = "Tema",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                SingleChoiceSegmentedButtonRow(modifier = Modifier.fillMaxWidth()) {
                    THEME_OPTIONS.forEachIndexed { index, (value, label) ->
                        SegmentedButton(
                            selected = preferences.theme == value,
                            onClick = {
                                if (preferences.theme != value) {
                                    store.updatePreferences(preferences.copy(theme = value))
                                }
                            },
                            shape = SegmentedButtonDefaults.itemShape(
                                index = index,
                                count = THEME_OPTIONS.size,
                            ),
                            label = { Text(text = label, maxLines = 1) },
                        )
                    }
                }
            }
        }

        item(key = "general_experience") {
            SettingsSectionCard(title = "Experiência") {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "Som ao concluir tarefa",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurface,
                        modifier = Modifier.weight(1f),
                    )
                    Switch(
                        checked = preferences.sound,
                        onCheckedChange = { enabled ->
                            store.updatePreferences(preferences.copy(sound = enabled))
                        },
                    )
                }
            }
        }

        item(key = "general_notifications") {
            NotificationSettings(state = state, store = store)
        }
    }
}
