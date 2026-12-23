package core

import (
	"regexp"
	"strings"
	"time"
)

// Small pure helpers every module needs the same way.

var (
	timeRE = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	dateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// ValidTime reports whether s is a wall-clock time "HH:MM" (00:00–23:59).
func ValidTime(s string) bool { return timeRE.MatchString(s) }

// ValidDate reports whether s is a real calendar day "YYYY-MM-DD".
func ValidDate(s string) bool {
	if !dateRE.MatchString(s) {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// BoolInt is a bool as SQLite stores it.
func BoolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Placeholders is "?, ?, …" for n query arguments.
func Placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// InClause makes "(?, ?, …)" and its arguments for "id IN "; without ids it is "(NULL)", which matches nothing.
func InClause(ids []int64) (string, []any) {
	if len(ids) == 0 {
		return "(NULL)", nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return "(" + Placeholders(len(ids)) + ")", args
}
