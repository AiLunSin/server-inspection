package engine

import (
	"context"
	"testing"
	"time"

	"sip/internal/model"
)

// T23：被跳过的计划触发点必须落一条 missed 运行记录。
func TestRecordMissedPersistsRun(t *testing.T) {
	eng, st := newEngine(t, fakeCollector{})
	planned := time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC)
	if err := eng.RecordMissed(context.Background(), "t1", planned); err != nil {
		t.Fatal(err)
	}
	runs, err := st.ListRuns(context.Background(), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range runs {
		if r.Status == model.RunMissed {
			if r.Trigger != model.TriggerCron || r.HostTotal != 0 {
				t.Fatalf("missed run = %#v", r)
			}
			if !r.PlannedAt.Equal(planned) {
				t.Fatalf("planned_at = %v, want %v", r.PlannedAt, planned)
			}
			return
		}
	}
	t.Fatal("missed run not persisted")
}
