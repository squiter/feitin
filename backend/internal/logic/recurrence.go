package logic

import (
	"fmt"
	"slices"
	"strings"
	"time"

	domainerrors "github.com/squiter/feitin/backend/internal/errors"
	"github.com/squiter/feitin/backend/internal/models"
)

const MaxRecurrenceInterval = 365

// ValidateRecurrenceRule checks that a recurrence rule is well-formed and returns a normalized copy.
func ValidateRecurrenceRule(rule models.RecurrenceRule) (models.RecurrenceRule, error) {
	switch rule.Mode {
	case models.RecurrenceModeFixed, models.RecurrenceModeAfterCompletion:
	default:
		return models.RecurrenceRule{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "recurrence mode must be 'fixed' or 'after_completion'")
	}

	switch rule.Unit {
	case models.RecurrenceUnitDay, models.RecurrenceUnitWeek, models.RecurrenceUnitMonth, models.RecurrenceUnitYear:
	default:
		return models.RecurrenceRule{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "recurrence unit must be day, week, month, or year")
	}

	if rule.Interval < 1 || rule.Interval > MaxRecurrenceInterval {
		return models.RecurrenceRule{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "recurrence interval must be between 1 and 365")
	}

	normalized := models.RecurrenceRule{
		Mode:     rule.Mode,
		Unit:     rule.Unit,
		Interval: rule.Interval,
	}

	if rule.MaybeDayOfMonth != nil {
		if rule.Unit != models.RecurrenceUnitMonth {
			return models.RecurrenceRule{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "day_of_month is only valid for monthly recurrence")
		}
		day := *rule.MaybeDayOfMonth
		if day < 1 || day > 31 {
			return models.RecurrenceRule{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "day_of_month must be between 1 and 31")
		}
		normalized.MaybeDayOfMonth = &day
	}

	if len(rule.Weekdays) > 0 {
		if rule.Unit != models.RecurrenceUnitWeek {
			return models.RecurrenceRule{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "weekdays are only valid for weekly recurrence")
		}
		seen := make(map[time.Weekday]struct{}, len(rule.Weekdays))
		dedup := make([]time.Weekday, 0, len(rule.Weekdays))
		for _, wd := range rule.Weekdays {
			if wd < time.Sunday || wd > time.Saturday {
				return models.RecurrenceRule{}, domainerrors.Wrap(domainerrors.ErrInvalidInput, "weekday must be between 0 (Sunday) and 6 (Saturday)")
			}
			if _, ok := seen[wd]; !ok {
				seen[wd] = struct{}{}
				dedup = append(dedup, wd)
			}
		}
		slices.Sort(dedup)
		normalized.Weekdays = dedup
	}

	return normalized, nil
}

// ComputeNextDueDate calculates the next YYYY-MM-DD due date when a recurring task is completed.
//
// For fixed recurrence ("todo ..."), the next date advances from currentDueDate (or completedOn if unset)
// until it is strictly after completedOn, so overdue fixed schedules catch up cleanly.
// For completion-relative recurrence ("todo! ..."), the next date advances once from completedOn.
func ComputeNextDueDate(
	rule models.RecurrenceRule,
	maybeCurrentDueDate *string,
	completedOn time.Time,
) (string, error) {
	normalized, err := ValidateRecurrenceRule(rule)
	if err != nil {
		return "", err
	}

	completedDay := calendarDay(completedOn)

	if normalized.Mode == models.RecurrenceModeAfterCompletion {
		next := advanceOnce(completedDay, normalized)
		return next.Format(time.DateOnly), nil
	}

	anchor := completedDay
	if maybeCurrentDueDate != nil && strings.TrimSpace(*maybeCurrentDueDate) != "" {
		parsed, err := time.Parse(time.DateOnly, *maybeCurrentDueDate)
		if err != nil {
			return "", domainerrors.Wrap(domainerrors.ErrInvalidInput, "invalid due_date format")
		}
		anchor = calendarDay(parsed)
	}

	next := advanceOnce(anchor, normalized)
	for !next.After(completedDay) {
		next = advanceOnce(next, normalized)
	}
	return next.Format(time.DateOnly), nil
}

func advanceOnce(from time.Time, rule models.RecurrenceRule) time.Time {
	switch rule.Unit {
	case models.RecurrenceUnitDay:
		return from.AddDate(0, 0, rule.Interval)
	case models.RecurrenceUnitWeek:
		if len(rule.Weekdays) == 0 {
			return from.AddDate(0, 0, 7*rule.Interval)
		}
		return nextWeekdayOccurrence(from, rule.Weekdays, rule.Interval)
	case models.RecurrenceUnitMonth:
		targetDay := from.Day()
		if rule.MaybeDayOfMonth != nil {
			targetDay = *rule.MaybeDayOfMonth
		}
		return addMonthsClamped(from, rule.Interval, targetDay)
	case models.RecurrenceUnitYear:
		return addYearsClamped(from, rule.Interval)
	default:
		return from.AddDate(0, 0, 1)
	}
}

func nextWeekdayOccurrence(from time.Time, sortedWeekdays []time.Weekday, weekInterval int) time.Time {
	// First check remaining selected weekdays later in the same calendar week (Sun..Sat).
	for _, wd := range sortedWeekdays {
		if wd > from.Weekday() {
			return from.AddDate(0, 0, int(wd-from.Weekday()))
		}
	}
	// Otherwise jump weekInterval weeks ahead from the start of the current week to the earliest selected weekday.
	startOfWeek := from.AddDate(0, 0, -int(from.Weekday()))
	nextWeekStart := startOfWeek.AddDate(0, 0, 7*weekInterval)
	return nextWeekStart.AddDate(0, 0, int(sortedWeekdays[0]))
}

func addMonthsClamped(from time.Time, months int, targetDay int) time.Time {
	totalMonths := from.Year()*12 + int(from.Month()-1) + months
	year := totalMonths / 12
	month := time.Month(totalMonths%12 + 1)
	lastDay := daysInMonth(year, month)
	day := targetDay
	if day > lastDay {
		day = lastDay
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func addYearsClamped(from time.Time, years int) time.Time {
	year := from.Year() + years
	month := from.Month()
	day := from.Day()
	lastDay := daysInMonth(year, month)
	if day > lastDay {
		day = lastDay
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func calendarDay(t time.Time) time.Time {
	utc := t.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}

// FormatWeekdaysCSV encodes sorted weekdays as comma-separated integers ("1,3,5") for SQLite storage.
func FormatWeekdaysCSV(weekdays []time.Weekday) string {
	if len(weekdays) == 0 {
		return ""
	}
	parts := make([]string, len(weekdays))
	for i, wd := range weekdays {
		parts[i] = fmt.Sprintf("%d", int(wd))
	}
	return strings.Join(parts, ",")
}
