package enrollment

import (
	"fmt"
	"sort"

	"github.com/google/uuid"
)

const DefaultMaxCredits = 24

// MaxCreditsForIPS computes the student's dynamic SKS allowance from their previous term IPS (PRD F-2.2).
// Freshmen without a prior IPS (nil) default to 24 SKS.
func MaxCreditsForIPS(ips *float64) int {
	if ips == nil {
		return DefaultMaxCredits
	}
	switch {
	case *ips >= 3.00:
		return 24
	case *ips >= 2.50:
		return 21
	case *ips >= 2.00:
		return 18
	default:
		return 15
	}
}

type ScheduleSlot struct {
	ClassSectionID uuid.UUID
	CourseCode     string
	SectionCode    string
	DayOfWeek      int16
	StartTime      string // "HH:MM"
	EndTime        string // "HH:MM"
}

// SortAndDedupeIDs sorts UUIDs in ascending lexicographical order (deterministic lock ordering)
// and removes duplicates to prevent deadlocks when students lock overlapping sets of classes.
func SortAndDedupeIDs(ids []uuid.UUID) []uuid.UUID {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].String() < out[j].String()
	})
	return out
}

// SchedulesConflict returns true when two slots fall on the same day and overlap
// (start_a < end_b AND start_b < end_a). Touching boundaries (e.g. 08:00-10:00 and 10:00-12:00) do not conflict.
func SchedulesConflict(a, b ScheduleSlot) bool {
	if a.DayOfWeek != b.DayOfWeek {
		return false
	}
	return a.StartTime < b.EndTime && b.StartTime < a.EndTime
}

// FindScheduleConflict checks both internal conflicts inside requested and conflicts against existing.
func FindScheduleConflict(requested, existing []ScheduleSlot) (string, bool) {
	for i := 0; i < len(requested); i++ {
		for j := i + 1; j < len(requested); j++ {
			if SchedulesConflict(requested[i], requested[j]) {
				return formatConflict(requested[i], requested[j]), true
			}
		}
		for _, ex := range existing {
			if SchedulesConflict(requested[i], ex) {
				return formatConflict(requested[i], ex), true
			}
		}
	}
	return "", false
}

func formatConflict(a, b ScheduleSlot) string {
	return fmt.Sprintf("schedule conflict between %s (%s %s-%s) and %s (%s %s-%s)",
		a.CourseCode, a.SectionCode, a.StartTime, a.EndTime,
		b.CourseCode, b.SectionCode, b.StartTime, b.EndTime,
	)
}
