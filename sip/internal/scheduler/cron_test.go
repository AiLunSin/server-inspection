package scheduler

import (
	"testing"
	"time"

	"sip/internal/model"
)

func TestParseCronEveryMinute(t *testing.T) {
	c, err := ParseCron("* * * * *")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 12, 0, 30, 0, time.UTC)
	got := c.Next(base)
	want := time.Date(2026, 1, 1, 12, 1, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("next = %v, want %v", got, want)
	}
}

func TestParseCronStep(t *testing.T) {
	c, err := ParseCron("*/5 * * * *")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 12, 2, 0, 0, time.UTC)
	got := c.Next(base)
	want := time.Date(2026, 1, 1, 12, 5, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("next = %v, want %v", got, want)
	}
}

func TestParseCronDailyWithTimezone(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseCron("0 2 * * *")
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 3, 0, 0, 0, loc)
	got := c.Next(base)
	want := time.Date(2026, 1, 2, 2, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("next = %v, want %v", got, want)
	}
}

func TestParseCronInvalid(t *testing.T) {
	for _, expr := range []string{"* * * *", "* * * * * *", "61 * * * *", "* 24 * * *", "*/0 * * * *"} {
		if _, err := ParseCron(expr); err == nil {
			t.Fatalf("expected error for %q", expr)
		}
	}
}

func TestIntervalNoDrift24h(t *testing.T) {
	s := Schedule{Interval: time.Minute}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	planned := start
	for i := 0; i < 24*60; i++ {
		planned = s.Next(planned)
	}
	if got := planned.Sub(start); got != 24*time.Hour {
		t.Fatalf("24h drift = %v", got)
	}
}

func TestCatchUpSkipsMissed(t *testing.T) {
	s := Schedule{Interval: time.Minute}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	next, skipped := s.CatchUp(now.Add(-3*time.Minute), now)
	if skipped < 3 {
		t.Fatalf("skipped = %d", skipped)
	}
	if !next.After(now) {
		t.Fatalf("next = %v not after now", next)
	}
}

func TestFromTaskValidation(t *testing.T) {
	if _, err := FromTask(taskWith("", "")); err == nil {
		t.Fatal("expected error for missing schedule")
	}
	if _, err := FromTask(taskWith("", "-1m")); err == nil {
		t.Fatal("expected error for negative interval")
	}
	if _, err := FromTask(taskWith("bad cron", "")); err == nil {
		t.Fatal("expected error for invalid cron")
	}
}

func taskWith(cronExpr, interval string) model.Task {
	return model.Task{ID: "t1", Cron: cronExpr, Interval: interval}
}
