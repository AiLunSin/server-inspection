package engine

import (
	"context"
	"testing"
	"time"

	"sip/internal/model"
)

// T22：报告明细必须留下当时的阈值快照。
func TestReportSnapshotsThreshold(t *testing.T) {
	eng, st := newEngine(t, fakeCollector{})
	runID, err := eng.Run(context.Background(), "t1", model.TriggerManual, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	view, err := st.RunView(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Samples) == 0 {
		t.Fatal("no samples")
	}
	th, ok := view.Samples[0].Detail["threshold"].(map[string]any)
	if !ok {
		t.Fatalf("threshold snapshot missing: %#v", view.Samples[0].Detail)
	}
	if th["critical"] != float64(90) {
		t.Fatalf("threshold snapshot = %#v", th)
	}
}
