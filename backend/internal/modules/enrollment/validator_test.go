package enrollment

import (
	"testing"

	"github.com/google/uuid"
)

func TestSortAndDedupeIDs(t *testing.T) {
	u1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	u2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	u3 := uuid.MustParse("00000000-0000-0000-0000-000000000003")

	got := SortAndDedupeIDs([]uuid.UUID{u3, u1, u2, u1, uuid.Nil, u3})
	if len(got) != 3 {
		t.Fatalf("expected 3 unique IDs, got %d", len(got))
	}
	if got[0] != u1 || got[1] != u2 || got[2] != u3 {
		t.Fatalf("expected ascending [%s %s %s], got %v", u1, u2, u3, got)
	}
}

func TestSchedulesConflict(t *testing.T) {
	mon0810 := ScheduleSlot{CourseCode: "IF101", SectionCode: "A", DayOfWeek: 1, StartTime: "08:00", EndTime: "10:00"}
	mon0911 := ScheduleSlot{CourseCode: "IF102", SectionCode: "A", DayOfWeek: 1, StartTime: "09:00", EndTime: "11:00"}
	mon1012 := ScheduleSlot{CourseCode: "IF103", SectionCode: "A", DayOfWeek: 1, StartTime: "10:00", EndTime: "12:00"}
	tue0810 := ScheduleSlot{CourseCode: "IF104", SectionCode: "A", DayOfWeek: 2, StartTime: "08:00", EndTime: "10:00"}

	if !SchedulesConflict(mon0810, mon0911) {
		t.Fatal("expected overlapping Monday slots to conflict")
	}
	if SchedulesConflict(mon0810, mon1012) {
		t.Fatal("expected back-to-back touching slots not to conflict")
	}
	if SchedulesConflict(mon0810, tue0810) {
		t.Fatal("expected different days not to conflict")
	}

	if msg, conflict := FindScheduleConflict([]ScheduleSlot{mon0810}, []ScheduleSlot{mon0911}); !conflict || msg == "" {
		t.Fatal("expected conflict against existing enrollment")
	}
}

func TestMaxCreditsForIPS(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }
	cases := []struct {
		name string
		ips  *float64
		want int
	}{
		{"nil freshman defaults to 24", nil, 24},
		{"3.50 gets 24", ptr(3.50), 24},
		{"3.00 boundary gets 24", ptr(3.00), 24},
		{"2.99 gets 21", ptr(2.99), 21},
		{"2.50 boundary gets 21", ptr(2.50), 21},
		{"2.49 gets 18", ptr(2.49), 18},
		{"2.00 boundary gets 18", ptr(2.00), 18},
		{"1.99 gets 15", ptr(1.99), 15},
		{"0.00 gets 15", ptr(0.00), 15},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MaxCreditsForIPS(tc.ips); got != tc.want {
				t.Fatalf("MaxCreditsForIPS(%v)=%d, want %d", tc.ips, got, tc.want)
			}
		})
	}
}
