package app.feitin

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

private val lavanda = darkColorScheme(
    primary = Color(0xFFFAD000), onPrimary = Color(0xFF211D35),
    primaryContainer = Color(0xFF403577), onPrimaryContainer = Color(0xFFFAF8FF),
    secondary = Color(0xFFC2A4FF), onSecondary = Color(0xFF231A4B),
    secondaryContainer = Color(0xFF393269), onSecondaryContainer = Color(0xFFEBE1FF),
    tertiary = Color(0xFFA5FF90), error = Color(0xFFFF7398),
    background = Color(0xFF14132B), onBackground = Color(0xFFF7F6FF),
    surface = Color(0xFF1D1B3D), onSurface = Color(0xFFF7F6FF),
    surfaceContainer = Color(0xFF211F46), surfaceContainerHigh = Color(0xFF2D2B55),
    surfaceVariant = Color(0xFF272452), onSurfaceVariant = Color(0xFFCAC6EC),
    outline = Color(0xFF9C92D6), outlineVariant = Color(0xFF4B4579),
)
private val ametista = lightColorScheme(
    primary = Color(0xFF6339DE), onPrimary = Color.White,
    secondary = Color(0xFF6D28D9), tertiary = Color(0xFF157746), error = Color(0xFFBE123C),
    background = Color(0xFFF6F5FC), onBackground = Color(0xFF1E1D40),
    surface = Color(0xFFFAF9FE), onSurface = Color(0xFF1E1D40),
    surfaceVariant = Color.White, onSurfaceVariant = Color(0xFF514C7A),
    outline = Color(0xFF786DA7), outlineVariant = Color(0xFFDCD6F5),
)

@Composable
fun FeitinTheme(theme: String, content: @Composable () -> Unit) {
    val dark = theme == "dark" || (theme == "system" && isSystemInDarkTheme())
    val colors = if (dark) lavanda else ametista
    MaterialTheme(colors, shapes = Shapes(small = RoundedCornerShape(10.dp), medium = RoundedCornerShape(12.dp))) {
        Box(Modifier.fillMaxSize()) {
            Canvas(Modifier.matchParentSize()) {
                val w = size.width
                val h = size.height
                val crest = if (dark) Color(0xFF403471) else Color(0xFFE1DBFA)
                drawRect(Brush.verticalGradient(listOf(crest, colors.background)))
                repeat(3) { band ->
                    val y = h * (0.22f + band * 0.19f)
                    val dy = h * if (band == 1) 0.16f else -0.13f
                    drawPath(Path().apply {
                        moveTo(0f, y)
                        cubicTo(w * 0.36f, y + dy, w * 0.65f, y - dy, w, y + dy * 0.5f)
                        lineTo(w, h); lineTo(0f, h); close()
                    }, colors.background.copy(alpha = 0.26f))
                }
            }
            content()
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FeitinSheet(
    title: String, onDismiss: () -> Unit,
    spacing: androidx.compose.ui.unit.Dp = 12.dp,
    content: @Composable ColumnScope.() -> Unit,
) {
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = MaterialTheme.colorScheme.surface) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp).imePadding()) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(title, Modifier.weight(1f), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                IconButton(onClick = onDismiss) { Icon(Icons.Default.Close, "Fechar") }
            }
            Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(spacing), content = content)
        }
    }
}
