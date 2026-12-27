package app.feitin

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.text.Normalizer
import java.time.LocalDate
import java.time.LocalTime

class QuickAddTest {
    private val fixedToday = LocalDate.of(2026, 12, 23) // Wednesday
    private val fixedTime = LocalTime.of(10, 0)

    private val projects = listOf(
        Project(id = "p-casa", ownerUserId = "u1", name = "Casa", visibility = "shared", color = "#ff9d00", sortOrder = 1),
        Project(id = "p-saude", ownerUserId = "u1", name = "Saúde", visibility = "personal", color = "#a5ff90", sortOrder = 2),
        Project(id = "p-viagem", ownerUserId = "u1", name = "Viagem Julho", visibility = "shared", color = "#ff628c", sortOrder = 3),
        Project(id = "p-trabalho", ownerUserId = "u1", name = "Trabalho", visibility = "personal", color = "#7e8cff", sortOrder = 4),
    )

    private val sections = listOf(
        Section(id = "s-super", projectId = "p-trabalho", name = "Super Projeto", sortOrder = 0),
    )

    @Test
    fun parsesFixedMonthlyRecurrenceAndProjectTagPtBr() {
        val res = parseQuickAdd("Pagar conta de luz todo dia 10 #Casa", projects, sections, fixedToday)
        assertEquals("Pagar conta de luz", res.title)
        assertEquals("p-casa", res.projectId)
        assertEquals("2027-01-10", res.dueDate)
        assertEquals(Recurrence(mode = "fixed", unit = "month", interval = 1, dayOfMonth = 10), res.recurrence)
    }

    @Test
    fun parsesCompletionRelativeRecurrencePtBrAndEn() {
        val pt = parseQuickAdd("Trocar filtro todo! 2 semanas #saude", projects, sections, fixedToday)
        assertEquals("Trocar filtro", pt.title)
        assertEquals("p-saude", pt.projectId)
        assertEquals("2026-12-23", pt.dueDate)
        assertEquals(Recurrence(mode = "after_completion", unit = "week", interval = 2), pt.recurrence)

        val en = parseQuickAdd("Change filter every! 3 days", projects, sections, fixedToday)
        assertEquals("Change filter", en.title)
        assertEquals(Recurrence(mode = "after_completion", unit = "day", interval = 3), en.recurrence)
    }

    @Test
    fun parsesMultipleWeekdaysWorkdaysWeekendsAndEveryOtherRules() {
        val multiPt = parseQuickAdd("Academia toda seg, qua e sex", projects, sections, fixedToday)
        assertEquals("Academia", multiPt.title)
        assertEquals(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(1, 3, 5)), multiPt.recurrence)
        assertEquals("2026-12-25", multiPt.dueDate)

        val multiEn = parseQuickAdd("Standup every mon, wed and fri 9:30am", projects, sections, fixedToday)
        assertEquals("Standup", multiEn.title)
        assertEquals("09:30", multiEn.dueTime)
        assertEquals(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(1, 3, 5)), multiEn.recurrence)

        val workPt = parseQuickAdd("Checar e-mail todo dia útil", projects, sections, fixedToday)
        assertEquals(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(1, 2, 3, 4, 5)), workPt.recurrence)

        val workEn = parseQuickAdd("Daily standup every weekday", projects, sections, fixedToday)
        assertEquals(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(1, 2, 3, 4, 5)), workEn.recurrence)

        val weekendEn = parseQuickAdd("Water plants every weekend", projects, sections, fixedToday)
        assertEquals(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(0, 6)), weekendEn.recurrence)

        val altPt = parseQuickAdd("Regar plantas dia sim, dia não", projects, sections, fixedToday)
        assertEquals("Regar plantas", altPt.title)
        assertEquals(Recurrence(mode = "fixed", unit = "day", interval = 2), altPt.recurrence)

        val altWkPt = parseQuickAdd("Reunião semana sim, semana não", projects, sections, fixedToday)
        assertEquals("Reunião", altWkPt.title)
        assertEquals(Recurrence(mode = "fixed", unit = "week", interval = 2), altWkPt.recurrence)

        val altEn = parseQuickAdd("Run every other day", projects, sections, fixedToday)
        assertEquals("Run", altEn.title)
        assertEquals(Recurrence(mode = "fixed", unit = "day", interval = 2), altEn.recurrence)

        val altMonth = parseQuickAdd("Review every! other month", projects, sections, fixedToday)
        assertEquals("Review", altMonth.title)
        assertEquals(Recurrence(mode = "after_completion", unit = "month", interval = 2), altMonth.recurrence)
    }

    @Test
    fun parsesNamedMonthsCompoundRelativesAnnualFixedDatesAndStartingDates() {
        val ptMonth = parseQuickAdd("Consulta 15 de janeiro 14h", projects, sections, fixedToday)
        assertEquals("Consulta", ptMonth.title)
        assertEquals("2027-01-15", ptMonth.dueDate)
        assertEquals("14:00", ptMonth.dueTime)

        val enMonth = parseQuickAdd("Flight jan 15 at 5pm", projects, sections, fixedToday)
        assertEquals("Flight", enMonth.title)
        assertEquals("2027-01-15", enMonth.dueDate)
        assertEquals("17:00", enMonth.dueTime)

        val nextWk = parseQuickAdd("Planejar sprint próxima semana", projects, sections, fixedToday)
        assertEquals("2026-12-28", nextWk.dueDate)

        val nextMo = parseQuickAdd("Budget next month", projects, sections, fixedToday)
        assertEquals("2027-01-01", nextMo.dueDate)

        val eom = parseQuickAdd("Fechar mês end of month", projects, sections, fixedToday)
        assertEquals("2026-12-31", eom.dueDate)

        val annual = parseQuickAdd("Comprar panetone todo 25 de dezembro", projects, sections, fixedToday)
        assertEquals("Comprar panetone", annual.title)
        assertEquals("2026-12-25", annual.dueDate)
        assertEquals(Recurrence(mode = "fixed", unit = "year", interval = 1), annual.recurrence)

        val annualNum = parseQuickAdd("Aniversário todo dia 03/04", projects, sections, fixedToday)
        assertEquals("Aniversário", annualNum.title)
        assertEquals("2027-04-03", annualNum.dueDate)
        assertEquals(Recurrence(mode = "fixed", unit = "year", interval = 1), annualNum.recurrence)

        val starting = parseQuickAdd("Relatório toda segunda a partir de 05/01", projects, sections, fixedToday)
        assertEquals("Relatório", starting.title)
        assertEquals("2027-01-05", starting.dueDate)
        assertEquals(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(1)), starting.recurrence)
    }

    @Test
    fun parsesDayPeriodsAndRelativeHoursPtBrAndEn() {
        val evening = parseQuickAdd("Jantar amanhã à noite", projects, sections, fixedToday)
        assertEquals("Jantar", evening.title)
        assertEquals("2026-12-24", evening.dueDate)
        assertEquals("19:00", evening.dueTime)

        val inHrs = parseQuickAdd("Ligar banco daqui a 2 horas", projects, sections, fixedToday, fixedTime, QuickAddIgnore())
        assertEquals("Ligar banco", inHrs.title)
        assertEquals("2026-12-23", inHrs.dueDate)
        assertEquals("12:00", inHrs.dueTime)

        val rollover = parseQuickAdd("Check server in 3 hours", projects, sections, fixedToday, LocalTime.of(22, 30), QuickAddIgnore())
        assertEquals("Check server", rollover.title)
        assertEquals("2026-12-24", rollover.dueDate)
        assertEquals("01:30", rollover.dueTime)

        val noonEn = parseQuickAdd("Lunch tomorrow noon", projects, sections, fixedToday)
        assertEquals("Lunch", noonEn.title)
        assertEquals("2026-12-24", noonEn.dueDate)
        assertEquals("12:00", noonEn.dueTime)

        val morning = parseQuickAdd("Café pela manhã", projects, sections, fixedToday)
        assertEquals("Café", morning.title)
        assertEquals("2026-12-23", morning.dueDate)
        assertEquals("09:00", morning.dueTime)
    }

    @Test
    fun parsesMultiWordProjectAndSectionAndSupportsIgnoreFlags() {
        val multi = parseQuickAdd("Reservar hotel #Viagem Julho amanhã", projects, sections, fixedToday)
        assertEquals("Reservar hotel", multi.title)
        assertEquals("p-viagem", multi.projectId)
        assertEquals("2026-12-24", multi.dueDate)

        val withSec = parseQuickAdd("Subir deploy #Trabalho/Super Projeto hoje", projects, sections, fixedToday)
        assertEquals("Subir deploy", withSec.title)
        assertEquals("p-trabalho", withSec.projectId)
        assertEquals("s-super", withSec.sectionId)
        assertEquals("2026-12-23", withSec.dueDate)

        val ignoredDate = parseQuickAdd("Fazer bolo hoje #Casa", projects, sections, fixedToday, fixedTime, QuickAddIgnore(date = true))
        assertEquals("Fazer bolo hoje", ignoredDate.title)
        assertNull(ignoredDate.dueDate)
        assertEquals("p-casa", ignoredDate.projectId)

        val ignoredAll = parseQuickAdd(
            "Pagar luz p1 @casa hoje todo dia #Casa",
            projects,
            sections,
            fixedToday,
            fixedTime,
            QuickAddIgnore(date = true, recurrence = true, project = true, priority = true, labels = true),
        )
        assertEquals("Pagar luz p1 @casa hoje todo dia #Casa", ignoredAll.title)
        assertEquals(4, ignoredAll.priority)
        assertEquals(emptyList<String>(), ignoredAll.labels)
        assertNull(ignoredAll.dueDate)
        assertNull(ignoredAll.recurrence)
        assertNull(ignoredAll.projectId)
    }

    @Test
    fun detectsHashAutocompleteTriggersAndRanksSuggestions() {
        val trig = findActiveHashTrigger("Comprar passagens #Trab", 23)
        assertEquals(QuickAddHashTrigger(start = 18, end = 23, query = "Trab"), trig)

        assertNull(findActiveHashTrigger("Comprar #Trab  ok", 17))
        assertNull(findActiveHashTrigger("email#tag", 9))

        val suggestions = getHashSuggestions("Trab", projects, sections)
        assertEquals(listOf("#Trabalho", "#Trabalho/Super Projeto"), suggestions.map { it.insertText })

        val secOnly = getHashSuggestions("Trabalho/Sup", projects, sections)
        assertEquals(listOf("#Trabalho/Super Projeto"), secOnly.map { it.insertText })
    }

    @Test
    fun matchesAndAutocompletesProjectsAndSectionsWithLeadingEmojis() {
        val emojiProjects = projects + Project(
            id = "p-feitin",
            ownerUserId = "u1",
            name = "✅ Feitin",
            visibility = "shared",
            color = "#a5ff90",
            sortOrder = 5,
        )
        val emojiSections = sections + Section(
            id = "s-feitos",
            projectId = "p-feitin",
            name = "✅ Feitos",
            sortOrder = 0,
        )

        val withoutEmoji = parseQuickAdd("Testando NLP no #Feitin hoje", emojiProjects, emojiSections, fixedToday)
        assertEquals("Testando NLP no", withoutEmoji.title)
        assertEquals("p-feitin", withoutEmoji.projectId)
        assertEquals("2026-12-23", withoutEmoji.dueDate)

        val withEmoji = parseQuickAdd("Testando NLP no #✅ Feitin/✅ Feitos amanhã", emojiProjects, emojiSections, fixedToday)
        assertEquals("Testando NLP no", withEmoji.title)
        assertEquals("p-feitin", withEmoji.projectId)
        assertEquals("s-feitos", withEmoji.sectionId)
        assertEquals("2026-12-24", withEmoji.dueDate)

        val cleanSection = parseQuickAdd("Deploy #Feitin/Feitos", emojiProjects, emojiSections, fixedToday)
        assertEquals("Deploy", cleanSection.title)
        assertEquals("p-feitin", cleanSection.projectId)
        assertEquals("s-feitos", cleanSection.sectionId)

        val sugg = getHashSuggestions("Feitin", emojiProjects, emojiSections)
        assertEquals(listOf("#✅ Feitin", "#✅ Feitin/✅ Feitos"), sugg.map { it.insertText })
    }

    @Test
    fun parsesPrioritiesAndLabelsWithoutTouchingEmails() {
        val res = parseQuickAdd("Pagar IPVA p1 @Finanças @urgente, enviar para foo@bar.com amanhã", projects, emptyList(), fixedToday)
        assertEquals(1, res.priority)
        assertEquals(listOf("finanças", "urgente"), res.labels)
        assertEquals("2026-12-24", res.dueDate)
        assertEquals("Pagar IPVA enviar para foo@bar.com", res.title)
    }

    @Test
    fun parsesBareMonthlyDaysOrdinalIntervalsLastDayAndOrdinalDates() {
        val r1 = parseQuickAdd("Rent every 9", projects, emptyList(), fixedToday)
        assertEquals(Recurrence(mode = "fixed", unit = "month", interval = 1, dayOfMonth = 9), r1.recurrence)
        assertEquals("2027-01-09", r1.dueDate)

        val r2 = parseQuickAdd("Water plants every 3th day", projects, emptyList(), fixedToday)
        assertEquals(Recurrence(mode = "fixed", unit = "day", interval = 3), r2.recurrence)

        val r3 = parseQuickAdd("Close books every last day", projects, emptyList(), fixedToday)
        assertEquals(Recurrence(mode = "fixed", unit = "month", interval = 1, dayOfMonth = 31), r3.recurrence)
        assertEquals("2026-12-31", r3.dueDate)

        val r4 = parseQuickAdd("Birthday every 8th Oct at 6pm", projects, emptyList(), fixedToday)
        assertEquals(Recurrence(mode = "fixed", unit = "year", interval = 1), r4.recurrence)
        assertEquals("2027-10-08", r4.dueDate)
        assertEquals("18:00", r4.dueTime)
    }

    @Test
    fun supportsCompactShorthandsWithoutFalsePositives() {
        val hj = parseQuickAdd("Ligar banco hj 15h", projects, emptyList(), fixedToday)
        assertEquals("Ligar banco", hj.title)
        assertEquals("2026-12-23", hj.dueDate)
        assertEquals("15:00", hj.dueTime)

        val amn = parseQuickAdd("Pagar boleto amn", projects, emptyList(), fixedToday)
        assertEquals("Pagar boleto", amn.title)
        assertEquals("2026-12-24", amn.dueDate)

        val dda = parseQuickAdd("Revisar PR dda", projects, emptyList(), fixedToday)
        assertEquals("Revisar PR", dda.title)
        assertEquals("2026-12-25", dda.dueDate)

        val fds = parseQuickAdd("Lavar carro fds", projects, emptyList(), fixedToday)
        assertEquals("Lavar carro", fds.title)
        assertEquals("2026-12-26", fds.dueDate)

        val eom = parseQuickAdd("Fechar contas eom", projects, emptyList(), fixedToday)
        assertEquals("Fechar contas", eom.title)
        assertEquals("2026-12-31", eom.dueDate)

        val plus3d = parseQuickAdd("Follow-up +3d", projects, emptyList(), fixedToday)
        assertEquals("Follow-up", plus3d.title)
        assertEquals("2026-12-26", plus3d.dueDate)

        val plus2s = parseQuickAdd("Revisao +2s", projects, emptyList(), fixedToday)
        assertEquals("Revisao", plus2s.title)
        assertEquals("2027-01-06", plus2s.dueDate)

        val plus1m = parseQuickAdd("Renovar +1m", projects, emptyList(), fixedToday)
        assertEquals("Renovar", plus1m.title)
        assertEquals("2027-01-23", plus1m.dueDate)

        val td = parseQuickAdd("Tomar vitamina td 08h", projects, emptyList(), fixedToday)
        assertEquals("Tomar vitamina", td.title)
        assertEquals("08:00", td.dueTime)
        assertEquals(Recurrence(mode = "fixed", unit = "day", interval = 1), td.recurrence)

        val du = parseQuickAdd("Checar emails du 09h", projects, emptyList(), fixedToday)
        assertEquals("Checar emails", du.title)
        assertEquals("09:00", du.dueTime)
        assertEquals(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(1, 2, 3, 4, 5)), du.recurrence)

        val neg = parseQuickAdd("Comprar impressora 3d", projects, emptyList(), fixedToday)
        assertNull(neg.dueDate)
        assertEquals("Comprar impressora 3d", neg.title)
    }

    @Test
    fun handlesEdgeCasesInvalidDatesNfdAccentsAndDeletedEntities() {
        // Empty / blank
        assertEquals(ParsedTask(title = ""), parseQuickAdd("   ", projects, sections, fixedToday))

        // Invalid calendar date 31/02 must not parse
        val invalidDate = parseQuickAdd("Evento 31/02", projects, sections, fixedToday)
        assertNull(invalidDate.dueDate)
        assertEquals("Evento 31/02", invalidDate.title)

        // Clamped day 31 in February
        val febToday = LocalDate.of(2026, 2, 10)
        val dia31 = parseQuickAdd("Fechamento dia 31", projects, sections, febToday)
        assertEquals("2026-02-28", dia31.dueDate)

        // NFD decomposed accents
        val nfdInput = Normalizer.normalize("Pagar médico amanhã #Saúde", Normalizer.Form.NFD)
        val nfdRes = parseQuickAdd(nfdInput, projects, sections, fixedToday)
        assertEquals("Pagar médico", nfdRes.title)
        assertEquals("p-saude", nfdRes.projectId)
        assertEquals("2026-12-24", nfdRes.dueDate)

        // Deleted project & section must be ignored
        val deletedProjects = listOf(
            Project(id = "p-del", ownerUserId = "u1", name = "Casa", deletedAt = "2026-12-01T00:00:00Z"),
        )
        val deletedSections = listOf(
            Section(id = "s-del", projectId = "p-trabalho", name = "Arquivo", deletedAt = "2026-12-01T00:00:00Z"),
        )
        val withDeleted = parseQuickAdd("Teste #Casa #Trabalho/Arquivo", deletedProjects + projects.filter { it.id == "p-trabalho" }, deletedSections, fixedToday)
        assertEquals("p-trabalho", withDeleted.projectId)
        assertNull(withDeleted.sectionId)
        assertEquals(emptyList<QuickAddHashSuggestion>(), getHashSuggestions("Casa", deletedProjects, emptyList()))

        // Weekday next/this prefixes (2026-12-23 is Wednesday)
        val thisWed = parseQuickAdd("Reunião quarta", projects, emptyList(), fixedToday)
        assertEquals("2026-12-30", thisWed.dueDate)
        val nextFri = parseQuickAdd("Reunião próxima sexta", projects, emptyList(), fixedToday)
        assertEquals("2027-01-01", nextFri.dueDate)

        // Prefix fallback matching
        val prefixProj = parseQuickAdd("Enviar report #Trab", projects, sections, fixedToday)
        assertEquals("Enviar report", prefixProj.title)
        assertEquals("p-trabalho", prefixProj.projectId)
    }

    @Test
    fun formatsRecurrenceLabelsMatchingWeb() {
        assertEquals("todo dia 10", recurrenceLabel(Recurrence(mode = "fixed", unit = "month", interval = 1, dayOfMonth = 10)))
        assertEquals("após concluir · a cada 2 sem", recurrenceLabel(Recurrence(mode = "after_completion", unit = "week", interval = 2)))
        assertEquals("dias úteis", recurrenceLabel(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(1, 2, 3, 4, 5))))
        assertEquals("fins de semana", recurrenceLabel(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(0, 6))))
        assertEquals("toda seg, qua, sex", recurrenceLabel(Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = listOf(1, 3, 5))))
        assertEquals("todo dia", recurrenceLabel(Recurrence(mode = "fixed", unit = "day", interval = 1)))
        assertEquals("toda semana", recurrenceLabel(Recurrence(mode = "fixed", unit = "week", interval = 1)))
        assertEquals("todo mês", recurrenceLabel(Recurrence(mode = "fixed", unit = "month", interval = 1)))
        assertEquals("todo ano", recurrenceLabel(Recurrence(mode = "fixed", unit = "year", interval = 1)))
        assertEquals("a cada 2 dias", recurrenceLabel(Recurrence(mode = "fixed", unit = "day", interval = 2)))
        assertEquals("a cada 3 meses", recurrenceLabel(Recurrence(mode = "fixed", unit = "month", interval = 3)))
        assertEquals("a cada 2 anos", recurrenceLabel(Recurrence(mode = "fixed", unit = "year", interval = 2)))
        assertEquals("após concluir · todo dia", recurrenceLabel(Recurrence(mode = "after_completion", unit = "day", interval = 1)))
    }
}
