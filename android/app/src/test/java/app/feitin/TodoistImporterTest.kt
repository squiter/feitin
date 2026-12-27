package app.feitin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.nio.charset.StandardCharsets
import java.time.LocalDate
import java.time.ZoneOffset
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

class TodoistImporterTest {
    private val fixedToday = LocalDate.of(2026, 12, 23)
    private val utc = ZoneOffset.UTC

    private val householdUser = User(
        id = "u-house",
        email = "house@example.com",
        displayName = "Casa",
        role = "member",
        scope = "household",
    )

    private val independentUser = User(
        id = "u-indep",
        email = "indep@example.com",
        displayName = "Indep",
        role = "member",
        scope = "isolated",
    )

    @Test
    fun `parses RFC-4180 CSV with BOM, quoted commas, escaped quotes, and multiline fields`() {
        val raw = "\uFEFFTYPE,CONTENT,DESCRIPTION,DATE\r\n" +
            "task,\"Comprar \"\"café\"\", leite\",\"Linha 1\nLinha 2\",2026-12-24\r\n"
        val rows = parseTodoistCsvRows(raw)
        assertEquals(
            listOf(
                listOf("TYPE", "CONTENT", "DESCRIPTION", "DATE"),
                listOf("task", "Comprar \"café\", leite", "Linha 1\nLinha 2", "2026-12-24"),
            ),
            rows,
        )
    }

    @Test
    fun `cleans Todoist backup numeric and alphanumeric ID suffixes and paths`() {
        assertEquals("Mercado", cleanTodoistProjectName("backup/Mercado [2314567890].csv"))
        assertEquals("Personal", cleanTodoistProjectName("Personal [6G3cPjRqVrWHMf5G].csv"))
        assertEquals("Inbox", cleanTodoistProjectName("Inbox [10001].csv"))
        assertEquals("✅ Feitin", cleanTodoistProjectName("✅ Feitin.csv"))
        assertEquals("Lista [A]", cleanTodoistProjectName("C:\\exports\\Lista [A].csv"))
        assertEquals("Importado do Todoist", cleanTodoistProjectName(" [123456].csv"))
    }

    @Test
    fun `detects Inbox in English and Portuguese regardless of case or accents`() {
        assertTrue(isTodoistInboxName("Inbox"))
        assertTrue(isTodoistInboxName("  inbox "))
        assertTrue(isTodoistInboxName("Caixa de Entrada"))
        assertTrue(isTodoistInboxName("Caíxa de Entráda"))
        assertFalse(isTodoistInboxName("Trabalho"))
    }

    @Test
    fun `imports projects, sections, ISO dates, deadlines, and PT-BR or EN recurring dates`() {
        val csv = listOf(
            "TYPE,CONTENT,DESCRIPTION,PRIORITY,INDENT,AUTHOR,RESPONSIBLE,DATE,DEADLINE",
            "task,Pagar luz,,1,1,,,todo dia 10,2027-01-15",
            "section,Hortifrúti,,,,,,,",
            "task,Banana prata,Pegar madura,4,1,,,2026-12-24 18:00,",
            "note,Comentário ignorado,,,,,,,",
            "section,Despensa,,,,,,,",
            "task,Trocar filtro,,2,1,,,every! 2 weeks,2027-02-01T12:00:00Z",
        ).joinToString("\n")

        val imported = parseTodoistCsv(csv, "Mercado.csv", fixedToday, utc)
        assertEquals("Mercado", imported.name)
        assertFalse(imported.isInbox)
        assertEquals(listOf("Hortifrúti", "Despensa"), imported.sections)
        assertEquals(3, imported.tasks.size)

        assertEquals(
            ImportedTodoistTask(
                title = "Pagar luz",
                sectionName = null,
                priority = 1,
                dueDate = "2027-01-10",
                deadlineDate = "2027-01-15",
                recurrence = Recurrence(mode = "fixed", unit = "month", interval = 1, dayOfMonth = 10),
            ),
            imported.tasks[0],
        )
        assertEquals(
            ImportedTodoistTask(
                title = "Banana prata",
                description = "Pegar madura",
                sectionName = "Hortifrúti",
                priority = null,
                dueDate = "2026-12-24",
                dueTime = "18:00",
            ),
            imported.tasks[1],
        )
        assertEquals(
            ImportedTodoistTask(
                title = "Trocar filtro",
                sectionName = "Despensa",
                priority = 2,
                dueDate = "2026-12-23",
                deadlineDate = "2027-02-01",
                recurrence = Recurrence(mode = "after_completion", unit = "week", interval = 2),
            ),
            imported.tasks[2],
        )
    }

    @Test
    fun `handles missing required headers, duplicate section names, and short rows safely`() {
        val noHeaders = parseTodoistCsv("FOO,BAR\n1,2\n", "Invalid.csv", fixedToday, utc)
        assertTrue(noHeaders.tasks.isEmpty())
        assertTrue(noHeaders.sections.isEmpty())

        val csv = listOf(
            "type,content,priority,date",
            "section,Compras",
            "section,Compras",
            "task,Sem colunas extras",
            "task,Com prioridade inválida,9",
        ).joinToString("\n")
        val parsed = parseTodoistCsv(csv, "Casa.csv", fixedToday, utc)
        assertEquals(listOf("Compras"), parsed.sections)
        assertEquals(2, parsed.tasks.size)
        assertEquals("Compras", parsed.tasks[0].sectionName)
        assertNull(parsed.tasks[1].priority)
    }

    @Test
    fun `extracts inline labels while preserving emails, deduplicating, trimming punctuation, and capping at 10`() {
        val csv = listOf(
            "TYPE,CONTENT,PRIORITY,DATE",
            "task,\"Enviar email para foo@bar.com @trabalho, @urgente! @Trabalho\",1,2026-12-24",
            "task,@solo,4,",
            "task,Muitas @l1 @l2 @l3 @l4 @l5 @l6 @l7 @l8 @l9 @l10 @l11 @l12,4,",
        ).joinToString("\n")

        val imported = parseTodoistCsv(csv, "Trabalho.csv", fixedToday, utc)
        assertEquals("Enviar email para foo@bar.com", imported.tasks[0].title)
        assertEquals(listOf("trabalho", "urgente"), imported.tasks[0].labels)
        assertEquals("@solo", imported.tasks[1].title)
        assertEquals(listOf("solo"), imported.tasks[1].labels)
        assertEquals(10, imported.tasks[2].labels?.size)
        assertEquals("l10", imported.tasks[2].labels?.last())
    }

    @Test
    fun `imports relative and absolute reminders and flags every-year tasks missing anchor date`() {
        val csv = listOf(
            "TYPE,CONTENT,DESCRIPTION,PRIORITY,DATE,REMINDER_TYPE,REMINDER_OFFSET,REMINDER_DATE",
            "task,Annual call,,4,every year at 18:00,,,",
            "reminder,relative,,4,,relative,30,",
            "reminder,relative-zero,,4,,relative,,",
            "reminder,out-of-range,,4,,relative,99999,",
            "task,Dentist,,1,2026-12-24,,,",
            "reminder,abs-iso,,4,,absolute,,2026-12-24 08:15",
            "reminder,abs-natural,,4,,absolute,,amanhã",
            "task,Monthly bill,,1,every 9,,,",
            "task,Month end,,4,every last day,,,",
            "task,Annual with anchor,,4,every 15 may,,,",
        ).joinToString("\n")

        val imported = parseTodoistCsv(csv, "Personal [6G3cPjRqVrWHMf5G].csv", fixedToday, utc)
        assertEquals("Personal", imported.name)

        val annual = imported.tasks[0]
        assertTrue(annual.missingAnchorDate)
        assertEquals("18:00", annual.dueTime)
        assertEquals(listOf("2026-12-23T17:30:00Z", "2026-12-23T18:00:00Z"), annual.reminders)

        val dentist = imported.tasks[1]
        assertEquals(listOf("2026-12-24T08:15:00Z", "2026-12-24T09:00:00Z"), dentist.reminders)

        assertEquals(Recurrence(mode = "fixed", unit = "month", interval = 1, dayOfMonth = 9), imported.tasks[2].recurrence)
        assertEquals("2027-01-09", imported.tasks[2].dueDate)

        assertEquals(Recurrence(mode = "fixed", unit = "month", interval = 1, dayOfMonth = 31), imported.tasks[3].recurrence)
        assertEquals("2026-12-31", imported.tasks[3].dueDate)

        assertFalse(imported.tasks[4].missingAnchorDate)
        assertEquals(Recurrence(mode = "fixed", unit = "year", interval = 1), imported.tasks[4].recurrence)
    }

    @Test
    fun `unpacks Todoist backup ZIP skipping macOS metadata, hidden files, non-CSV, and empty projects`() {
        val zipBytes = createZipBytes(
            mapOf(
                "__MACOSX/._Inbox [1].csv" to "garbage".toByteArray(),
                ".DS_Store" to "binary".toByteArray(),
                "notes.txt" to "TYPE,CONTENT\ntask,Ignore".toByteArray(),
                "Casa [2222].csv" to "TYPE,CONTENT,DATE\nsection,Cozinha,\ntask,Comprar café,amanhã\n".toByteArray(),
                "Inbox [1111].csv" to "TYPE,CONTENT,DATE\ntask,Ideia rápida,hoje\n".toByteArray(),
                "Vazio [3333].csv" to "TYPE,CONTENT,DATE\n".toByteArray(),
                "✅ Saúde [4444].csv" to "TYPE,CONTENT\ntask,Agendar exame\n".toByteArray(),
            ),
        )

        val projects = parseTodoistBackupZip(zipBytes, fixedToday, utc)
        assertEquals(listOf("Inbox", "Casa", "✅ Saúde"), projects.map { it.name })
        assertTrue(projects[0].isInbox)
        assertEquals("Ideia rápida", projects[0].tasks[0].title)
        assertEquals(listOf("Cozinha"), projects[1].sections)
        assertEquals("2026-12-24", projects[1].tasks[0].dueDate)
        assertEquals("✅ Saúde", projects[2].name)
    }

    @Test
    fun `bounded reads reject oversized streams, oversized zips, zip bombs, and excessive entry counts`() {
        val tooBig = ByteArray(1024) { 'a'.code.toByte() }
        assertThrows(TodoistImportLimitException::class.java) {
            readBytesBounded(ByteArrayInputStream(tooBig), maxBytes = 512L)
        }

        val overLimitZip = ByteArray((MAX_ZIP_FILE_BYTES + 1).toInt())
        assertThrows(TodoistImportLimitException::class.java) {
            parseTodoistBackupZip(overLimitZip, fixedToday, utc)
        }

        // Zip bomb test: highly compressible single CSV > MAX_CSV_BYTES
        val hugeCsv = buildString {
            append("TYPE,CONTENT\n")
            val line = "task,${"x".repeat(1000)}\n"
            while (length <= MAX_CSV_BYTES + 4096) {
                append(line)
            }
        }
        val bombZip = createZipBytes(mapOf("Bomb.csv" to hugeCsv.toByteArray(StandardCharsets.UTF_8)))
        assertTrue(bombZip.size < MAX_ZIP_FILE_BYTES)
        assertThrows(TodoistImportLimitException::class.java) {
            parseTodoistBackupZip(bombZip, fixedToday, utc)
        }

        // Excessive ZIP entry count
        val manyEntries = LinkedHashMap<String, ByteArray>()
        for (i in 0..MAX_ZIP_ENTRIES) {
            manyEntries["empty_$i.txt"] = ByteArray(0)
        }
        val manyEntriesZip = createZipBytes(manyEntries)
        assertThrows(TodoistImportLimitException::class.java) {
            parseTodoistBackupZip(manyEntriesZip, fixedToday, utc)
        }
    }

    @Test
    fun `buildTodoistImportPlan maps Inbox, existing Inbox sections, selection, visibility, colors, sort orders, and reminders`() {
        val existingInbox = Project(
            id = "proj-inbox",
            ownerUserId = householdUser.id,
            name = "Caixa de Entrada",
            visibility = "personal",
            isInbox = true,
            sortOrder = 0,
        )
        val existingProject = Project(
            id = "proj-work",
            ownerUserId = householdUser.id,
            name = "Trabalho",
            visibility = "personal",
            sortOrder = 1,
        )
        val existingInboxSection = Section(
            id = "sec-existing",
            projectId = existingInbox.id,
            name = "Rotina",
            sortOrder = 2,
        )
        val existingTask = Task(
            id = "t-existing",
            projectId = existingInbox.id,
            title = "Existente",
            sortOrder = 9,
        )
        val workspace = Workspace(
            user = householdUser,
            projects = listOf(existingInbox, existingProject),
            sections = listOf(existingInboxSection),
            tasks = listOf(existingTask),
        )

        val preview = listOf(
            ImportedTodoistProject(
                key = "Inbox.csv",
                name = "Inbox",
                isInbox = true,
                selected = true,
                visibility = "shared", // Inbox stays in existing inbox, never shared
                sections = listOf("Rotina", "Nova Seção"),
                tasks = listOf(
                    ImportedTodoistTask(title = "Na rotina", sectionName = "Rotina"),
                    ImportedTodoistTask(
                        title = "Na nova",
                        sectionName = "Nova Seção",
                        reminders = listOf("2026-12-24T09:00:00Z"),
                    ),
                ),
            ),
            ImportedTodoistProject(
                key = "Casa.csv",
                name = "Casa",
                isInbox = false,
                selected = true,
                visibility = "shared",
                sections = listOf("Sala"),
                tasks = listOf(
                    ImportedTodoistTask(
                        title = "Limpar sofá",
                        description = "Usar aspirador",
                        sectionName = "Sala",
                        priority = 2,
                        labels = listOf("limpeza"),
                        dueDate = "2026-12-25",
                        dueTime = "10:00",
                    ),
                ),
            ),
            ImportedTodoistProject(
                key = "Ignorado.csv",
                name = "Ignorado",
                isInbox = false,
                selected = false,
                tasks = listOf(ImportedTodoistTask(title = "Não importar")),
            ),
        )

        var seq = 1
        val plan = buildTodoistImportPlan(preview, workspace) { "id-${seq++}" }

        assertEquals(2, plan.selectedProjectCount)
        assertEquals(1, plan.projects.size)
        val createdCasa = plan.projects.single()
        assertEquals("Casa", createdCasa.name)
        assertEquals("shared", createdCasa.visibility)
        assertFalse(createdCasa.isInbox)
        assertEquals(2, createdCasa.sortOrder)
        assertEquals(PROJECT_COLOR_SWATCHES[0].hex, createdCasa.color)

        // Inbox reused "Rotina", created "Nova Seção" at sortOrder 3; Casa created "Sala" at sortOrder 0
        assertEquals(2, plan.sections.size)
        assertEquals(existingInbox.id, plan.sections[0].projectId)
        assertEquals("Nova Seção", plan.sections[0].name)
        assertEquals(3, plan.sections[0].sortOrder)
        assertEquals(createdCasa.id, plan.sections[1].projectId)
        assertEquals("Sala", plan.sections[1].name)
        assertEquals(0, plan.sections[1].sortOrder)

        assertEquals(3, plan.tasks.size)
        assertEquals(existingInbox.id, plan.tasks[0].projectId)
        assertEquals(existingInboxSection.id, plan.tasks[0].sectionId)
        assertEquals(4, plan.tasks[0].priority)
        assertEquals(10, plan.tasks[0].sortOrder)

        assertEquals(plan.sections[0].id, plan.tasks[1].sectionId)
        assertEquals(11, plan.tasks[1].sortOrder)

        assertEquals(createdCasa.id, plan.tasks[2].projectId)
        assertEquals(plan.sections[1].id, plan.tasks[2].sectionId)
        assertEquals("Usar aspirador", plan.tasks[2].description)
        assertEquals(2, plan.tasks[2].priority)
        assertEquals(listOf("limpeza"), plan.tasks[2].labels)
        assertEquals(12, plan.tasks[2].sortOrder)

        assertEquals(listOf(PendingTodoistReminder(plan.tasks[1].id, "2026-12-24T09:00:00Z")), plan.reminders)
    }

    @Test
    fun `buildTodoistImportPlan forces personal visibility for isolated users and creates regular project if Inbox missing`() {
        val workspace = Workspace(user = independentUser)
        val preview = listOf(
            ImportedTodoistProject(
                key = "Inbox.csv",
                name = "Inbox",
                isInbox = true,
                selected = true,
                visibility = "shared",
                tasks = listOf(ImportedTodoistTask(title = "Task 1")),
            ),
            ImportedTodoistProject(
                key = "Viagem.csv",
                name = "Viagem",
                isInbox = false,
                selected = true,
                visibility = "shared",
                tasks = listOf(ImportedTodoistTask(title = "Task 2")),
            ),
        )

        var seq = 1
        val plan = buildTodoistImportPlan(preview, workspace) { "id-${seq++}" }
        assertEquals(2, plan.projects.size)
        assertTrue(plan.projects.all { it.visibility == "personal" })
        assertTrue(plan.projects.none { it.isInbox })
        assertEquals(listOf("Inbox", "Viagem"), plan.projects.map { it.name })
    }

    private fun createZipBytes(entries: Map<String, ByteArray>): ByteArray {
        val baos = ByteArrayOutputStream()
        ZipOutputStream(baos, StandardCharsets.UTF_8).use { zos ->
            for ((name, data) in entries) {
                zos.putNextEntry(ZipEntry(name))
                zos.write(data)
                zos.closeEntry()
            }
        }
        return baos.toByteArray()
    }
}
