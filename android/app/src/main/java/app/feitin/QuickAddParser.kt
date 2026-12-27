package app.feitin

import java.text.Normalizer
import java.time.DateTimeException
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.util.Locale

data class ParsedTask(
    val title: String,
    val projectId: String? = null,
    val sectionId: String? = null,
    val dueDate: String? = null,
    val dueTime: String? = null,
    val priority: Int = 4,
    val labels: List<String> = emptyList(),
    val recurrence: Recurrence? = null,
)

internal data class QuickAddIgnore(
    val date: Boolean = false,
    val recurrence: Boolean = false,
    val project: Boolean = false,
    val priority: Boolean = false,
    val labels: Boolean = false,
)

internal data class QuickAddHashTrigger(
    val start: Int,
    val end: Int,
    val query: String,
)

internal data class QuickAddHashSuggestion(
    val key: String,
    val projectId: String,
    val projectName: String,
    val projectColor: String,
    val isShared: Boolean,
    val sectionId: String? = null,
    val sectionName: String? = null,
    val insertText: String,
)

private val WEEKDAY_MAP: Map<String, Int> = mapOf(
    // PT-BR
    "domingo" to 0,
    "dom" to 0,
    "segunda" to 1,
    "seg" to 1,
    "terca" to 2,
    "ter" to 2,
    "quarta" to 3,
    "qua" to 3,
    "quinta" to 4,
    "qui" to 4,
    "sexta" to 5,
    "sex" to 5,
    "sabado" to 6,
    "sab" to 6,
    // EN
    "sunday" to 0,
    "sun" to 0,
    "monday" to 1,
    "mon" to 1,
    "tuesday" to 2,
    "tue" to 2,
    "tues" to 2,
    "wednesday" to 3,
    "wed" to 3,
    "thursday" to 4,
    "thu" to 4,
    "thur" to 4,
    "thurs" to 4,
    "friday" to 5,
    "fri" to 5,
    "saturday" to 6,
    "sat" to 6,
)

private val MONTH_MAP: Map<String, Int> = mapOf(
    // PT-BR
    "janeiro" to 1,
    "jan" to 1,
    "fevereiro" to 2,
    "fev" to 2,
    "marco" to 3,
    "mar" to 3,
    "abril" to 4,
    "abr" to 4,
    "maio" to 5,
    "mai" to 5,
    "junho" to 6,
    "jun" to 6,
    "julho" to 7,
    "jul" to 7,
    "agosto" to 8,
    "ago" to 8,
    "setembro" to 9,
    "set" to 9,
    "outubro" to 10,
    "out" to 10,
    "novembro" to 11,
    "nov" to 11,
    "dezembro" to 12,
    "dez" to 12,
    // EN
    "january" to 1,
    "february" to 2,
    "feb" to 2,
    "march" to 3,
    "april" to 4,
    "apr" to 4,
    "may" to 5,
    "june" to 6,
    "july" to 7,
    "august" to 8,
    "aug" to 8,
    "september" to 9,
    "sep" to 9,
    "sept" to 9,
    "october" to 10,
    "oct" to 10,
    "november" to 11,
    "december" to 12,
    "dec" to 12,
)

private val WEEKDAY_SHORT_PT = arrayOf("dom", "seg", "ter", "qua", "qui", "sex", "sáb")

private const val WEEKDAY_TOKEN =
    "(?:domingo|dom|segunda(?:-feira)?|seg|ter[cç]a(?:-feira)?|ter|quarta(?:-feira)?|qua|quinta(?:-feira)?|qui|sexta(?:-feira)?|sex|s[aá]bado|sab|sunday|sun|monday|mon|tuesday|tues|tue|wednesday|wed|thursday|thurs|thur|thu|friday|fri|saturday|sat)"

private const val MONTH_TOKEN =
    "(?:janeiro|january|jan|fevereiro|february|fev|feb|mar[cç]o|march|mar|abril|april|abr|apr|maio|may|mai|junho|june|jun|julho|july|jul|agosto|august|ago|aug|setembro|september|sept|set|sep|outubro|october|out|oct|novembro|november|nov|dezembro|december|dez|dec)"

private val COMBINING_DIACRITICS_RE = Regex("[\\u0300-\\u036f]")
private val WHITESPACE_RUN_RE = Regex("\\s+")

private val EXPLICIT_NUM_DATE_RE = Regex("(?:^|\\s)(\\d{1,2})[/-](\\d{1,2})(?:[/-](\\d{4}))?(?=$|[\\s,;.])")
private val ISO_DATE_RE = Regex("(?:^|\\s)(\\d{4})-(\\d{2})-(\\d{2})(?=$|[\\s,;.])")
private val DAY_MONTH_RE = Regex(
    "(?:^|\\s)(\\d{1,2})(?:st|nd|rd|th)?(?:\\s+(?:de|of))?\\s+($MONTH_TOKEN)(?:\\s+(?:de\\s+)?(\\d{4}))?(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val MONTH_DAY_RE = Regex(
    "(?:^|\\s)($MONTH_TOKEN)\\s+(\\d{1,2})(?:st|nd|rd|th)?(?:,?\\s+(\\d{4}))?(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val DAY_ONLY_RE = Regex("(?:^|\\s)dia\\s+(\\d{1,2})(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val PLUS_OFFSET_RE = Regex("(?:^|\\s)\\+(\\d{1,3})([dswm])(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val IN_INTERVAL_RE = Regex(
    "(?:^|\\s)(?:em|daqui\\s+a|in)\\s+(\\d{1,3})\\s+(dias?|days?|semanas?|sem|weeks?|wks?|m[eê]s|meses|months?|mos?)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val AFTER_TOMORROW_RE = Regex("(?:^|\\s)(?:depois\\s+de\\s+amanh[aã]|dep\\s+amn|dda)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val END_OF_MONTH_RE = Regex(
    "(?:^|\\s)(?:final\\s+do\\s+m[eê]s|fim\\s+do\\s+m[eê]s|[uú]ltimo\\s+dia\\s+do\\s+m[eê]s|end\\s+of\\s+month|eom)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val NEXT_WEEK_RE = Regex(
    "(?:^|\\s)(?:pr[oó]xima\\s+semana|prox\\s+sem|semana\\s+que\\s+vem|sem\\s+q\\s+vem|next\\s+week|nxt\\s+wk)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val NEXT_MONTH_RE = Regex(
    "(?:^|\\s)(?:pr[oó]ximo\\s+m[eê]s|prox\\s+m[eê]s|m[eê]s\\s+que\\s+vem|m[eê]s\\s+q\\s+vem|next\\s+month|nxt\\s+mo)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val WEEKEND_RE = Regex("(?:^|\\s)(?:fim\\s+de\\s+semana|fds|weekend|wknd)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val TOMORROW_RE = Regex("(?:^|\\s)(?:amanh[aã]|amn|tomorrow|tmrw|tmr|tom)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val TODAY_RE = Regex("(?:^|\\s)(?:hoje|hj|today|tod)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val WEEKDAY_WITH_PREFIX_RE = Regex(
    "(?:^|\\s)(?:(?:pr[oó]xim[ao]|est[ae]|next|this)\\s+)?($WEEKDAY_TOKEN)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val HAS_NEXT_PREFIX_RE = Regex("(?:pr[oó]xim[ao]|next)\\s+", RegexOption.IGNORE_CASE)

private val HASH_FALLBACK_RE = Regex("(?:^|\\s)#([^\\s#/]+)(?:/([^\\s#]+))?")
private val STARTING_DATE_RE = Regex(
    "(?:^|\\s)(?:a\\s+partir\\s+de|starting)\\s+([^\\s]+(?:\\s+de\\s+[^\\s]+|\\s+\\d{1,2})?)",
    RegexOption.IGNORE_CASE,
)
private val ANNUAL_NUM_RE = Regex("(?:^|\\s)(todo!?|every!?|ev!?)\\s+(?:dia\\s+)?(\\d{1,2})[/-](\\d{1,2})(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val ANNUAL_DAY_MONTH_RE = Regex(
    "(?:^|\\s)(todo!?|every!?|ev!?)\\s+(?:dia\\s+)?(\\d{1,2})(?:st|nd|rd|th)?(?:\\s+(?:de|of))?\\s+($MONTH_TOKEN)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val ANNUAL_MONTH_DAY_RE = Regex(
    "(?:^|\\s)(todo!?|every!?|ev!?)\\s+($MONTH_TOKEN)\\s+(\\d{1,2})(?:st|nd|rd|th)?(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val WORKDAYS_REC_RE = Regex(
    "(?:^|\\s)(?:todo!?\\s+dia\\s+[uú]til|todos\\s+os\\s+dias\\s+[uú]teis|dias\\s+[uú]teis|every!?\\s+(?:weekday|workday)|ev!?\\s+(?:weekday|workday))(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val WEEKEND_REC_RE = Regex(
    "(?:^|\\s)(?:todo!?\\s+fim\\s+de\\s+semana|todos\\s+os\\s+fins\\s+de\\s+semana|every!?\\s+weekend|ev!?\\s+weekend)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val EVERY_OTHER_RE = Regex(
    "(?:^|\\s)(?:dia\\s+sim,?\\s+dia\\s+n[aã]o|semana\\s+sim,?\\s+semana\\s+n[aã]o|(?:every!?|ev!?)\\s+other\\s+(day|week|month|year))(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val LAST_DAY_REC_RE = Regex(
    "(?:^|\\s)(todo!?|every!?|ev!?)\\s+(?:[uú]ltimo\\s+dia(?:\\s+do\\s+m[eê]s)?|last\\s+day(?:\\s+of\\s+(?:the\\s+)?month)?)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val INTERVAL_REC_RE = Regex(
    "(?:^|\\s)(todo!?|a\\s+cada!?|every!?|ev!?)\\s+(\\d{1,3})(?:st|nd|rd|th)?\\s+(dias?|days?|semanas?|sem|weeks?|wks?|m[eê]s|meses|months?|mos?|anos?|years?|yrs?)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val DAY_OF_MONTH_REC_RE = Regex(
    "(?:^|\\s)(todo!?|every!?|ev!?)\\s+(?:dia\\s+(\\d{1,2})|(?:the\\s+)?(\\d{1,2})(?:st|nd|rd|th)?)(?=$|[\\s,;.])",
    RegexOption.IGNORE_CASE,
)
private val MULTI_WEEKDAY_REC_RE = Regex(
    "(?:^|\\s)(tod[ao]s?\\s+as|tod[ao]!?|every!?|ev!?)\\s+($WEEKDAY_TOKEN(?:(?:\\s*,\\s*|\\s+(?:e|and)\\s+)$WEEKDAY_TOKEN)*)(?=$|[\\s;.])",
    RegexOption.IGNORE_CASE,
)
private val DU_SHORTHAND_RE = Regex("(?:^|\\s)du(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val SIMPLE_REC_PATTERNS: List<Pair<Regex, String>> = listOf(
    Regex("(?:^|\\s)(?:td|evd|todo!?\\s+dia|todos\\s+os\\s+dias|diariamente|(?:every!?|ev!?)\\s+day|daily)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "day",
    Regex("(?:^|\\s)(?:toda!?\\s+semana|semanalmente|(?:every!?|ev!?)\\s+week|weekly)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "week",
    Regex("(?:^|\\s)(?:todo!?\\s+m[eê]s|mensalmente|(?:every!?|ev!?)\\s+month|monthly)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "month",
    Regex("(?:^|\\s)(?:todo!?\\s+ano|anualmente|(?:every!?|ev!?)\\s+year|yearly|annually)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "year",
)

private val IN_HOURS_RE = Regex("(?:^|\\s)(?:em|daqui\\s+a|in)\\s+(\\d{1,2})\\s+(?:horas?|hrs?|hours?)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val AMPM_TIME_RE = Regex("(?:^|\\s)(?:(?:at|[aà]s)\\s+)?(\\d{1,2})(?::(\\d{2}))?\\s*(am|pm)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val TIME_24H_RE = Regex("(?:^|\\s)(?:(?:[aà]s|at)\\s+)?(\\d{1,2})(?:h(\\d{2})?|:(\\d{2}))(?=$|[\\s,;.])", RegexOption.IGNORE_CASE)
private val DAY_PERIODS: List<Pair<Regex, String>> = listOf(
    Regex("(?:^|\\s)(?:(?:de|pela)\\s+)?(?:manh[aã]|morning)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "09:00",
    Regex("(?:^|\\s)(?:ao\\s+)?(?:meio-dia|noon)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "12:00",
    Regex("(?:^|\\s)(?:[aà]\\s+|de\\s+)?(?:tarde|afternoon)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "14:00",
    Regex("(?:^|\\s)(?:[aà]\\s+|de\\s+)?(?:noite|evening)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "19:00",
    Regex("(?:^|\\s)(?:[aà]\\s+)?(?:meia-noite|midnight)(?=$|[\\s,;.])", RegexOption.IGNORE_CASE) to "00:00",
)

private val PRIORITY_RE = Regex("(?:^|\\s)(p[1-4])(?=\\s|$)", RegexOption.IGNORE_CASE)
private val LABEL_RE = Regex("(^|\\s)@([^\\s@#]{1,32})(?=\\s|$)")
private val LABEL_TRAILING_PUNCT_RE = Regex("[.,;:!?]+$")
private val WEEKDAY_SPLIT_RE = Regex("(?:\\s*,\\s*|\\s+(?:e|and)\\s+)", RegexOption.IGNORE_CASE)

private fun stripAccents(s: String): String {
    val nfd = Normalizer.normalize(s, Normalizer.Form.NFD)
    return COMBINING_DIACRITICS_RE.replace(nfd, "").lowercase(Locale.ROOT)
}

private fun isLeadingEmojiOrSpaceCodePoint(cp: Int): Boolean {
    if (Character.isWhitespace(cp)) return true
    if (cp == 0xFE0F || cp == 0xFE0E || cp == 0x200D || cp == 0x20E3) return true
    if (cp in 0x1F000..0x1FAFF || cp in 0x2600..0x27BF || cp in 0x2300..0x23FF || cp in 0x2B00..0x2BFF) return true
    if (cp in 0x1F1E6..0x1F1FF || cp in 0xE0020..0xE007F) return true
    return Character.getType(cp) == Character.OTHER_SYMBOL.toInt()
}

private fun stripLeadingEmoji(s: String): String {
    var idx = 0
    while (idx < s.length) {
        val cp = s.codePointAt(idx)
        if (!isLeadingEmojiOrSpaceCodePoint(cp)) break
        idx += Character.charCount(cp)
    }
    return s.substring(idx).trim()
}

private fun isHashTokenBoundaryChar(c: Char): Boolean {
    return c.isWhitespace() || c == ',' || c == ';' || c == '.'
}

private fun matchNormalizedAt(working: String, startIdx: Int, targetNorm: String): Int {
    val acc = StringBuilder()
    var idx = startIdx
    while (idx < working.length && acc.length < targetNorm.length) {
        val cp = working.codePointAt(idx)
        val charCount = Character.charCount(cp)
        val ch = working.substring(idx, idx + charCount)
        idx += charCount
        acc.append(stripAccents(ch))
        if (!targetNorm.startsWith(acc.toString())) {
            return -1
        }
    }
    if (acc.toString() != targetNorm) return -1
    if (idx < working.length && !isHashTokenBoundaryChar(working[idx])) {
        return -1
    }
    return idx
}

private fun dayOfWeekZeroSun(date: LocalDate): Int = date.dayOfWeek.value % 7

private fun nextWeekday(base: LocalDate, targetDow: Int, allowToday: Boolean = false): LocalDate {
    val currentDow = dayOfWeekZeroSun(base)
    var delta = (targetDow - currentDow + 7) % 7
    if (delta == 0 && !allowToday) delta = 7
    return base.plusDays(delta.toLong())
}

private fun nextOfWeekdays(base: LocalDate, weekdays: List<Int>): LocalDate {
    val currentDow = dayOfWeekZeroSun(base)
    var bestDelta = 8
    for (target in weekdays) {
        var delta = (target - currentDow + 7) % 7
        if (delta == 0) delta = 7
        if (delta < bestDelta) bestDelta = delta
    }
    return base.plusDays((if (bestDelta == 8) 1 else bestDelta).toLong())
}

private fun nextDayOfMonth(base: LocalDate, dayOfMonth: Int): LocalDate {
    fun clamp(ym: LocalDate): LocalDate {
        val clampedDay = minOf(dayOfMonth, ym.lengthOfMonth())
        return ym.withDayOfMonth(clampedDay)
    }
    return if (base.dayOfMonth <= dayOfMonth) clamp(base) else clamp(base.plusMonths(1))
}

private fun nextMonthDay(base: LocalDate, month: Int, day: Int, explicitYear: Int? = null): LocalDate? {
    val year = explicitYear ?: base.year
    val candidate = try {
        LocalDate.of(year, month, day)
    } catch (_: DateTimeException) {
        return null
    }
    if (explicitYear == null && candidate.isBefore(base)) {
        return try {
            LocalDate.of(year + 1, month, day)
        } catch (_: DateTimeException) {
            null
        }
    }
    return candidate
}

private fun endOfMonth(base: LocalDate): LocalDate = base.withDayOfMonth(base.lengthOfMonth())

private fun startOfNextMonth(base: LocalDate): LocalDate = base.plusMonths(1).withDayOfMonth(1)

private fun parseUnit(raw: String): String? {
    val clean = stripAccents(raw)
    return when {
        clean.startsWith("dia") || clean.startsWith("day") -> "day"
        clean.startsWith("sem") || clean.startsWith("week") || clean == "wk" || clean == "wks" -> "week"
        clean.startsWith("mes") || clean.startsWith("month") || clean == "mo" || clean == "mos" -> "month"
        clean.startsWith("ano") || clean.startsWith("year") || clean == "yr" || clean == "yrs" -> "year"
        else -> null
    }
}

private fun parseWeekdayToken(raw: String): Int? {
    val key = stripAccents(raw).replace("-feira", "")
    return WEEKDAY_MAP[key]
}

private fun parseWeekdayList(rawList: String): List<Int> {
    val tokens = WEEKDAY_SPLIT_RE.split(rawList).map { it.trim() }.filter { it.isNotEmpty() }
    val set = sortedSetOf<Int>()
    for (tok in tokens) {
        val dow = parseWeekdayToken(tok) ?: return emptyList()
        set.add(dow)
    }
    return set.toList()
}

private fun extractSingleDate(working: String, today: LocalDate): Pair<String?, String> {
    // 0. ISO YYYY-MM-DD
    ISO_DATE_RE.find(working)?.let { m ->
        val year = m.groupValues[1].toIntOrNull()
        val month = m.groupValues[2].toIntOrNull()
        val day = m.groupValues[3].toIntOrNull()
        if (year != null && month != null && day != null) {
            val iso = nextMonthDay(today, month, day, year)
            if (iso != null) return iso.toString() to working.replaceRange(m.range, " ")
        }
    }

    // 1. Explicit numeric dd/mm[/yyyy] or dd-mm[-yyyy]
    EXPLICIT_NUM_DATE_RE.find(working)?.let { m ->
        val day = m.groupValues[1].toIntOrNull()
        val month = m.groupValues[2].toIntOrNull()
        val year = m.groupValues[3].takeIf { it.isNotEmpty() }?.toIntOrNull()
        if (day != null && month != null && month in 1..12 && day in 1..31) {
            val iso = nextMonthDay(today, month, day, year)
            if (iso != null) return iso.toString() to working.replaceRange(m.range, " ")
        }
    }

    // 2. Named month day-first: "15 de janeiro [2027]", "15 jan", "8th Oct", "8th of October"
    DAY_MONTH_RE.find(working)?.let { m ->
        val day = m.groupValues[1].toIntOrNull()
        val month = MONTH_MAP[stripAccents(m.groupValues[2])]
        val year = m.groupValues[3].takeIf { it.isNotEmpty() }?.toIntOrNull()
        if (day != null && month != null && day in 1..31) {
            val iso = nextMonthDay(today, month, day, year)
            if (iso != null) return iso.toString() to working.replaceRange(m.range, " ")
        }
    }

    // 3. EN month-first: "jan 15", "january 15th", "dec 25 2026"
    MONTH_DAY_RE.find(working)?.let { m ->
        val month = MONTH_MAP[stripAccents(m.groupValues[1])]
        val day = m.groupValues[2].toIntOrNull()
        val year = m.groupValues[3].takeIf { it.isNotEmpty() }?.toIntOrNull()
        if (month != null && day != null && day in 1..31) {
            val iso = nextMonthDay(today, month, day, year)
            if (iso != null) return iso.toString() to working.replaceRange(m.range, " ")
        }
    }

    // 4. "dia 20" (PT-BR)
    DAY_ONLY_RE.find(working)?.let { m ->
        val day = m.groupValues[1].toIntOrNull()
        if (day != null && day in 1..31) {
            return nextDayOfMonth(today, day).toString() to working.replaceRange(m.range, " ")
        }
    }

    // 5a. Compact relative offsets: "+3d", "+2s" / "+2w", "+1m"
    PLUS_OFFSET_RE.find(working)?.let { m ->
        val count = m.groupValues[1].toLongOrNull()
        if (count != null) {
            when (m.groupValues[2].lowercase(Locale.ROOT)) {
                "d" -> return today.plusDays(count).toString() to working.replaceRange(m.range, " ")
                "s", "w" -> return today.plusWeeks(count).toString() to working.replaceRange(m.range, " ")
                "m" -> return today.plusMonths(count).toString() to working.replaceRange(m.range, " ")
            }
        }
    }

    // 5b. Relative intervals: "em 3 dias", "daqui a 2 semanas", "in 2 weeks", "in 1 month"
    IN_INTERVAL_RE.find(working)?.let { m ->
        val count = m.groupValues[1].toLongOrNull()
        val unit = parseUnit(m.groupValues[2])
        if (count != null && unit != null) {
            val target = when (unit) {
                "day" -> today.plusDays(count)
                "week" -> today.plusWeeks(count)
                "month" -> today.plusMonths(count)
                else -> null
            }
            if (target != null) return target.toString() to working.replaceRange(m.range, " ")
        }
    }

    // 6. Compound relative phrases & shorthands (PT-BR + EN)
    AFTER_TOMORROW_RE.find(working)?.let { m ->
        return today.plusDays(2).toString() to working.replaceRange(m.range, " ")
    }
    END_OF_MONTH_RE.find(working)?.let { m ->
        return endOfMonth(today).toString() to working.replaceRange(m.range, " ")
    }
    NEXT_WEEK_RE.find(working)?.let { m ->
        return nextWeekday(today, 1).toString() to working.replaceRange(m.range, " ")
    }
    NEXT_MONTH_RE.find(working)?.let { m ->
        return startOfNextMonth(today).toString() to working.replaceRange(m.range, " ")
    }
    WEEKEND_RE.find(working)?.let { m ->
        return nextWeekday(today, 6).toString() to working.replaceRange(m.range, " ")
    }

    // 7. Tomorrow / Today (PT-BR + EN + shorthands)
    TOMORROW_RE.find(working)?.let { m ->
        return today.plusDays(1).toString() to working.replaceRange(m.range, " ")
    }
    TODAY_RE.find(working)?.let { m ->
        return today.toString() to working.replaceRange(m.range, " ")
    }

    // 8. Weekday with optional "próxima / esta / next / this"
    WEEKDAY_WITH_PREFIX_RE.find(working)?.let { m ->
        val dow = parseWeekdayToken(m.groupValues[1])
        if (dow != null) {
            val hasNextPrefix = HAS_NEXT_PREFIX_RE.containsMatchIn(m.value)
            val target = if (hasNextPrefix) {
                nextWeekday(today.plusDays(7), dow, allowToday = true)
            } else {
                nextWeekday(today, dow, allowToday = false)
            }
            return target.toString() to working.replaceRange(m.range, " ")
        }
    }

    return null to working
}

fun parseQuickAdd(
    input: String,
    projects: List<Project>,
    sections: List<Section>,
    today: LocalDate,
): ParsedTask = parseQuickAdd(
    input = input,
    projects = projects,
    sections = sections,
    today = today,
    nowTime = LocalTime.now(),
    ignore = QuickAddIgnore(),
)

internal fun parseQuickAdd(
    input: String,
    projects: List<Project>,
    sections: List<Section>,
    today: LocalDate,
    nowTime: LocalTime,
    ignore: QuickAddIgnore,
): ParsedTask {
    var working = Normalizer.normalize(input.trim(), Normalizer.Form.NFC)
    if (working.isEmpty()) {
        return ParsedTask(title = "")
    }

    var dueDate: String? = null
    var dueTime: String? = null
    var recurrence: Recurrence? = null
    var projectId: String? = null
    var sectionId: String? = null

    // 1. Extract #Project or #Project/Section (supports multi-word names and leading emojis, longest match first)
    if (!ignore.project && working.contains('#')) {
        val activeProjects = projects.filter { it.deletedAt == null }
        val activeSections = sections.filter { it.deletedAt == null }

        data class TargetCand(
            val project: Project,
            val section: Section?,
            val normalized: String,
        )

        val candidates = ArrayList<TargetCand>()
        val seenKeys = HashSet<String>()
        fun addCand(project: Project, rawLabel: String, section: Section? = null) {
            val normalized = stripAccents(rawLabel.trim())
            if (normalized.isEmpty()) return
            val dedupKey = "${project.id}:${section?.id ?: ""}:$normalized"
            if (seenKeys.add(dedupKey)) {
                candidates.add(TargetCand(project, section, normalized))
            }
        }

        for (p in activeProjects) {
            val pClean = stripLeadingEmoji(p.name)
            val pVariants = if (pClean.isNotEmpty() && pClean != p.name) listOf(p.name, pClean) else listOf(p.name)

            for (s in activeSections) {
                if (s.projectId != p.id) continue
                val sClean = stripLeadingEmoji(s.name)
                val sVariants = if (sClean.isNotEmpty() && sClean != s.name) listOf(s.name, sClean) else listOf(s.name)
                for (pv in pVariants) {
                    for (sv in sVariants) {
                        addCand(p, "$pv/$sv", s)
                    }
                }
            }
            for (pv in pVariants) {
                addCand(p, pv)
            }
        }
        candidates.sortByDescending { it.normalized.length }

        var matched = false
        var hashIdx = working.indexOf('#')
        while (hashIdx != -1 && !matched) {
            if (hashIdx == 0 || working[hashIdx - 1].isWhitespace()) {
                for (cand in candidates) {
                    val endIdx = matchNormalizedAt(working, hashIdx + 1, cand.normalized)
                    if (endIdx != -1) {
                        projectId = cand.project.id
                        sectionId = cand.section?.id
                        working = working.substring(0, hashIdx) + " " + working.substring(endIdx)
                        matched = true
                        break
                    }
                }
            }
            if (!matched) {
                hashIdx = working.indexOf('#', hashIdx + 1)
            }
        }

        if (!matched) {
            for (m in HASH_FALLBACK_RE.findAll(working)) {
                val rawProj = m.groupValues[1]
                val projNeedle = stripAccents(stripLeadingEmoji(rawProj).ifEmpty { rawProj })
                val foundProj = activeProjects.firstOrNull { p ->
                    val full = stripAccents(p.name)
                    val clean = stripAccents(stripLeadingEmoji(p.name))
                    full == projNeedle || clean == projNeedle
                } ?: activeProjects.firstOrNull { p ->
                    val full = stripAccents(p.name)
                    val clean = stripAccents(stripLeadingEmoji(p.name))
                    full.startsWith(projNeedle) || clean.startsWith(projNeedle)
                }

                if (foundProj != null) {
                    projectId = foundProj.id
                    val rawSec = m.groupValues[2]
                    if (rawSec.isNotEmpty()) {
                        val secNeedle = stripAccents(stripLeadingEmoji(rawSec).ifEmpty { rawSec })
                        val foundSec = activeSections.firstOrNull { s ->
                            if (s.projectId != foundProj.id) return@firstOrNull false
                            val full = stripAccents(s.name)
                            val clean = stripAccents(stripLeadingEmoji(s.name))
                            full.startsWith(secNeedle) || clean.startsWith(secNeedle)
                        }
                        if (foundSec != null) {
                            sectionId = foundSec.id
                        }
                    }
                    working = working.replaceRange(m.range, " ")
                    break
                }
            }
        }
    }

    // 2. Extract recurrence rules (PT-BR + EN)
    if (!ignore.recurrence) {
        // 2a. "a partir de <date>" / "starting <date>" paired with recurrence
        var startingDate: String? = null
        STARTING_DATE_RE.find(working)?.let { m ->
            val (parsedStart, _) = extractSingleDate(m.groupValues[1], today)
            if (parsedStart != null) {
                startingDate = parsedStart
                working = working.replaceRange(m.range, " ")
            }
        }

        // 2b. Annual fixed date
        ANNUAL_NUM_RE.find(working)?.let { m ->
            val day = m.groupValues[2].toIntOrNull()
            val month = m.groupValues[3].toIntOrNull()
            val iso = if (day != null && month != null) nextMonthDay(today, month, day) else null
            if (iso != null) {
                val mode = if ('!' in m.groupValues[1]) "after_completion" else "fixed"
                recurrence = Recurrence(mode = mode, unit = "year", interval = 1)
                dueDate = startingDate ?: iso.toString()
                working = working.replaceRange(m.range, " ")
            }
        }

        if (recurrence == null) {
            ANNUAL_DAY_MONTH_RE.find(working)?.let { m ->
                val day = m.groupValues[2].toIntOrNull()
                val month = MONTH_MAP[stripAccents(m.groupValues[3])]
                val iso = if (day != null && month != null) nextMonthDay(today, month, day) else null
                if (iso != null) {
                    val mode = if ('!' in m.groupValues[1]) "after_completion" else "fixed"
                    recurrence = Recurrence(mode = mode, unit = "year", interval = 1)
                    dueDate = startingDate ?: iso.toString()
                    working = working.replaceRange(m.range, " ")
                }
            }
        }

        if (recurrence == null) {
            ANNUAL_MONTH_DAY_RE.find(working)?.let { m ->
                val month = MONTH_MAP[stripAccents(m.groupValues[2])]
                val day = m.groupValues[3].toIntOrNull()
                val iso = if (day != null && month != null) nextMonthDay(today, month, day) else null
                if (iso != null) {
                    val mode = if ('!' in m.groupValues[1]) "after_completion" else "fixed"
                    recurrence = Recurrence(mode = mode, unit = "year", interval = 1)
                    dueDate = startingDate ?: iso.toString()
                    working = working.replaceRange(m.range, " ")
                }
            }
        }

        // 2c. Weekdays / Workdays / Weekends
        if (recurrence == null) {
            WORKDAYS_REC_RE.find(working)?.let { m ->
                val mode = if ('!' in m.value) "after_completion" else "fixed"
                val wds = listOf(1, 2, 3, 4, 5)
                recurrence = Recurrence(mode = mode, unit = "week", interval = 1, weekdays = wds)
                dueDate = startingDate ?: nextOfWeekdays(today, wds).toString()
                working = working.replaceRange(m.range, " ")
            }
        }

        if (recurrence == null) {
            WEEKEND_REC_RE.find(working)?.let { m ->
                val mode = if ('!' in m.value) "after_completion" else "fixed"
                val wds = listOf(0, 6)
                recurrence = Recurrence(mode = mode, unit = "week", interval = 1, weekdays = wds)
                dueDate = startingDate ?: nextOfWeekdays(today, wds).toString()
                working = working.replaceRange(m.range, " ")
            }
        }

        // 2d. "dia sim, dia não" / "semana sim, semana não" / "every other day|week|month|year"
        if (recurrence == null) {
            EVERY_OTHER_RE.find(working)?.let { m ->
                val mode = if ('!' in m.value) "after_completion" else "fixed"
                val rawText = stripAccents(m.value)
                val unitArg = m.groupValues[1].lowercase(Locale.ROOT)
                val unit = when {
                    rawText.contains("semana") || unitArg == "week" -> "week"
                    unitArg == "month" -> "month"
                    unitArg == "year" -> "year"
                    else -> "day"
                }
                recurrence = Recurrence(mode = mode, unit = unit, interval = 2)
                if (startingDate != null) dueDate = startingDate
                working = working.replaceRange(m.range, " ")
            }
        }

        // 2e. Monthly last day
        if (recurrence == null) {
            LAST_DAY_REC_RE.find(working)?.let { m ->
                val mode = if ('!' in m.groupValues[1]) "after_completion" else "fixed"
                recurrence = Recurrence(mode = mode, unit = "month", interval = 1, dayOfMonth = 31)
                dueDate = startingDate ?: endOfMonth(today).toString()
                working = working.replaceRange(m.range, " ")
            }
        }

        // 2f. Interval (checked before bare monthly day)
        if (recurrence == null) {
            INTERVAL_REC_RE.find(working)?.let { m ->
                val interval = m.groupValues[2].toIntOrNull()
                val unit = parseUnit(m.groupValues[3])
                if (unit != null && interval != null && interval in 1..365) {
                    val mode = if ('!' in m.groupValues[1]) "after_completion" else "fixed"
                    recurrence = Recurrence(mode = mode, unit = unit, interval = interval)
                    if (startingDate != null) dueDate = startingDate
                    working = working.replaceRange(m.range, " ")
                }
            }
        }

        // 2f2. Monthly day: "todo dia 10" / "every 10th" / "every 9"
        if (recurrence == null) {
            DAY_OF_MONTH_REC_RE.find(working)?.let { m ->
                val dayStr = m.groupValues[2].ifEmpty { m.groupValues[3] }
                val day = dayStr.toIntOrNull()
                if (day != null && day in 1..31) {
                    val mode = if ('!' in m.groupValues[1]) "after_completion" else "fixed"
                    recurrence = Recurrence(mode = mode, unit = "month", interval = 1, dayOfMonth = day)
                    dueDate = startingDate ?: nextDayOfMonth(today, day).toString()
                    working = working.replaceRange(m.range, " ")
                }
            }
        }

        // 2g. Single or multiple weekdays
        if (recurrence == null) {
            MULTI_WEEKDAY_REC_RE.find(working)?.let { m ->
                val wds = parseWeekdayList(m.groupValues[2])
                if (wds.isNotEmpty()) {
                    val mode = if ('!' in m.groupValues[1]) "after_completion" else "fixed"
                    recurrence = Recurrence(mode = mode, unit = "week", interval = 1, weekdays = wds)
                    dueDate = startingDate ?: nextOfWeekdays(today, wds).toString()
                    working = working.replaceRange(m.range, " ")
                }
            }
        }

        // 2h. Simple periodic phrases & shorthands ("td", "evd", "du")
        if (recurrence == null) {
            DU_SHORTHAND_RE.find(working)?.let { m ->
                val wds = listOf(1, 2, 3, 4, 5)
                recurrence = Recurrence(mode = "fixed", unit = "week", interval = 1, weekdays = wds)
                dueDate = startingDate ?: nextOfWeekdays(today, wds).toString()
                working = working.replaceRange(m.range, " ")
            }
        }

        if (recurrence == null) {
            for ((re, unit) in SIMPLE_REC_PATTERNS) {
                val m = re.find(working)
                if (m != null) {
                    val mode = if ('!' in m.value) "after_completion" else "fixed"
                    recurrence = Recurrence(mode = mode, unit = unit, interval = 1)
                    if (startingDate != null) dueDate = startingDate
                    working = working.replaceRange(m.range, " ")
                    break
                }
            }
        }
    }

    // 3. Extract time and date
    if (!ignore.date) {
        // 3a. "daqui a N horas" / "em N horas" / "in N hours"
        IN_HOURS_RE.find(working)?.let { m ->
            val hrs = m.groupValues[1].toLongOrNull()
            if (hrs != null && hrs in 1..72) {
                val target = LocalDateTime.of(today, nowTime).plusHours(hrs)
                if (dueDate == null) dueDate = target.toLocalDate().toString()
                dueTime = String.format(Locale.ROOT, "%02d:%02d", target.hour, target.minute)
                working = working.replaceRange(m.range, " ")
            }
        }

        // 3b. 12h am/pm
        if (dueTime == null) {
            AMPM_TIME_RE.find(working)?.let { m ->
                var hh = m.groupValues[1].toIntOrNull()
                val mm = m.groupValues[2].ifEmpty { "0" }.toIntOrNull()
                val meridiem = m.groupValues[3].lowercase(Locale.ROOT)
                if (hh != null && mm != null && hh in 1..12 && mm in 0..59) {
                    if (meridiem == "am" && hh == 12) hh = 0
                    if (meridiem == "pm" && hh != 12) hh += 12
                    dueTime = String.format(Locale.ROOT, "%02d:%02d", hh, mm)
                    working = working.replaceRange(m.range, " ")
                }
            }
        }

        // 3c. 24h
        if (dueTime == null) {
            TIME_24H_RE.find(working)?.let { m ->
                val hh = m.groupValues[1].toIntOrNull()
                val mmStr = m.groupValues[2].ifEmpty { m.groupValues[3] }.ifEmpty { "0" }
                val mm = mmStr.toIntOrNull()
                if (hh != null && mm != null && hh in 0..23 && mm in 0..59) {
                    dueTime = String.format(Locale.ROOT, "%02d:%02d", hh, mm)
                    working = working.replaceRange(m.range, " ")
                }
            }
        }

        // 3d. Day periods
        if (dueTime == null) {
            for ((re, time) in DAY_PERIODS) {
                val m = re.find(working)
                if (m != null) {
                    dueTime = time
                    working = working.replaceRange(m.range, " ")
                    break
                }
            }
        }

        // 4. Single date
        if (dueDate == null) {
            val (parsedDate, rest) = extractSingleDate(working, today)
            if (parsedDate != null) {
                dueDate = parsedDate
                working = rest
            }
        }

        if (dueDate == null && (dueTime != null || recurrence != null)) {
            dueDate = today.toString()
        }
    } else if (dueDate == null && recurrence != null) {
        dueDate = today.toString()
    }

    // 5. Priority token: p1..p4
    var priority = 4
    if (!ignore.priority) {
        PRIORITY_RE.find(working)?.let { m ->
            priority = m.groupValues[1].substring(1).toInt()
            working = working.replaceRange(m.range, " ")
        }
    }

    // 6. @label tokens (preserving emails like foo@bar.com)
    val labels = mutableListOf<String>()
    if (!ignore.labels) {
        val seen = HashSet<String>()
        working = LABEL_RE.replace(working) { m ->
            val lead = m.groupValues[1]
            val rawTag = m.groupValues[2]
            val clean = LABEL_TRAILING_PUNCT_RE.replace(rawTag, "").lowercase(Locale.ROOT)
            if (clean.isEmpty()) {
                m.value
            } else {
                if (seen.add(clean) && labels.size < 10) {
                    labels.add(clean)
                }
                lead
            }
        }
    }

    val cleanTitle = WHITESPACE_RUN_RE.replace(working, " ").trim()
    return ParsedTask(
        title = cleanTitle.ifEmpty { input.trim() },
        projectId = projectId,
        sectionId = sectionId,
        dueDate = dueDate,
        dueTime = dueTime,
        priority = priority,
        labels = labels,
        recurrence = recurrence,
    )
}

fun recurrenceLabel(rule: Recurrence): String {
    val prefix = if (rule.mode == "after_completion") "após concluir · " else ""
    val weekdays = rule.weekdays
    if (rule.unit == "week" && !weekdays.isNullOrEmpty()) {
        val sorted = weekdays.sorted()
        val key = sorted.joinToString(",")
        if (key == "1,2,3,4,5") return "${prefix}dias úteis"
        if (key == "0,6") return "${prefix}fins de semana"
        val names = sorted.joinToString(", ") { d ->
            WEEKDAY_SHORT_PT.getOrElse(d) { d.toString() }
        }
        return "${prefix}toda $names"
    }
    if (rule.interval == 1) {
        when (rule.unit) {
            "day" -> return "${prefix}todo dia"
            "week" -> return "${prefix}toda semana"
            "month" -> {
                val dom = rule.dayOfMonth
                return if (dom != null && dom > 0) "${prefix}todo dia $dom" else "${prefix}todo mês"
            }
            "year" -> return "${prefix}todo ano"
        }
    }
    val plural = when (rule.unit) {
        "day" -> "dias"
        "week" -> "sem"
        "month" -> "meses"
        "year" -> "anos"
        else -> rule.unit
    }
    return "${prefix}a cada ${rule.interval} $plural"
}

internal fun findActiveHashTrigger(text: String, caret: Int): QuickAddHashTrigger? {
    val safeCaret = caret.coerceIn(0, text.length)
    val before = text.substring(0, safeCaret)
    val hashIdx = before.lastIndexOf('#')
    if (hashIdx == -1) return null
    if (hashIdx > 0 && !before[hashIdx - 1].isWhitespace()) return null
    val query = before.substring(hashIdx + 1)
    if (query.contains("  ")) return null
    return QuickAddHashTrigger(start = hashIdx, end = safeCaret, query = query)
}

internal fun getHashSuggestions(
    query: String,
    projects: List<Project>,
    sections: List<Section>,
): List<QuickAddHashSuggestion> {
    val activeProjects = projects.filter { it.deletedAt == null }
    val activeSections = sections.filter { it.deletedAt == null }
    val qNorm = stripAccents(query.trim())

    val out = mutableListOf<QuickAddHashSuggestion>()
    val hasSlash = qNorm.contains('/')
    val parts = if (hasSlash) qNorm.split('/', limit = 2) else listOf(qNorm, "")
    val projPart = parts[0]
    val secPart = parts.getOrElse(1) { "" }

    for (p in activeProjects) {
        val pNorm = stripAccents(p.name)
        val pClean = stripAccents(stripLeadingEmoji(p.name))
        val projMatches = projPart.isEmpty() || pNorm.contains(projPart) || pClean.contains(projPart)
        if (!projMatches) continue

        val pColor = p.color.ifBlank { "#b362ff" }
        val isShared = p.visibility == "shared"

        if (!hasSlash) {
            out.add(
                QuickAddHashSuggestion(
                    key = "p:${p.id}",
                    projectId = p.id,
                    projectName = p.name,
                    projectColor = pColor,
                    isShared = isShared,
                    insertText = "#${p.name}",
                ),
            )
        }

        for (s in activeSections) {
            if (s.projectId != p.id) continue
            val sNorm = stripAccents(s.name)
            val sClean = stripAccents(stripLeadingEmoji(s.name))
            if (!hasSlash || secPart.isEmpty() || sNorm.contains(secPart) || sClean.contains(secPart)) {
                out.add(
                    QuickAddHashSuggestion(
                        key = "s:${s.id}",
                        projectId = p.id,
                        projectName = p.name,
                        projectColor = pColor,
                        isShared = isShared,
                        sectionId = s.id,
                        sectionName = s.name,
                        insertText = "#${p.name}/${s.name}",
                    ),
                )
            }
        }
    }

    return out
        .sortedWith(
            compareBy<QuickAddHashSuggestion>(
                { s ->
                    val full = stripAccents(s.projectName)
                    val clean = stripAccents(stripLeadingEmoji(s.projectName))
                    if (full.startsWith(projPart) || clean.startsWith(projPart)) 0 else 1
                },
                { s -> if (s.sectionId != null) 1 else 0 },
            ),
        )
        .take(8)
}
