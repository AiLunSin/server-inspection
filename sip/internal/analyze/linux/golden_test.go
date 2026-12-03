package linux

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sip/internal/analyze"
	"sip/internal/model"
)

type goldenInput struct {
	Want     []string          `json:"want"`
	Disks    []string          `json:"disks"`
	GapMS    int               `json:"gap_ms"`
	Sections map[string]string `json:"sections"`
}

type goldenExpected struct {
	Key            string            `json:"key"`
	Instance       string            `json:"instance"`
	Status         string            `json:"status"`
	Value          float64           `json:"value"`
	DetailContains map[string]string `json:"detail_contains"`
}

type goldenCase struct {
	Input    goldenInput      `json:"input"`
	Expected []goldenExpected `json:"expected"`
}

// TestGolden 用固定输入快照比对解析结果（T35）。sample 不含时间，避免时钟抖动。
func TestGolden(t *testing.T) {
	dirs, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		t.Run(d.Name(), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", d.Name(), "golden.json"))
			if err != nil {
				t.Fatal(err)
			}
			var gc goldenCase
			if err := json.Unmarshal(raw, &gc); err != nil {
				t.Fatal(err)
			}

			want := make([]model.ItemKey, 0, len(gc.Input.Want))
			for _, k := range gc.Input.Want {
				want = append(want, model.ItemKey(k))
			}
			in := analyze.Parsed{
				Sections:    gc.Input.Sections,
				Want:        want,
				CollectedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				Disks:       gc.Input.Disks,
				Gap:         time.Duration(gc.Input.GapMS) * time.Millisecond,
			}
			got := NewParser().Parse(in)

			if len(got) != len(gc.Expected) {
				t.Fatalf("sample count = %d, want %d: %#v", len(got), len(gc.Expected), got)
			}
			byKey := map[string]model.Sample{}
			for _, s := range got {
				byKey[string(s.Key)+"|"+s.Instance] = s
			}
			for _, e := range gc.Expected {
				s, ok := byKey[e.Key+"|"+e.Instance]
				if !ok {
					t.Fatalf("missing sample %s|%s", e.Key, e.Instance)
				}
				if string(s.Status) != e.Status {
					t.Fatalf("%s|%s status = %s, want %s", e.Key, e.Instance, s.Status, e.Status)
				}
				if e.Status == "ok" && math.Abs(s.Value-e.Value) > 0.02 {
					t.Fatalf("%s|%s value = %v, want %v", e.Key, e.Instance, s.Value, e.Value)
				}
				for k, v := range e.DetailContains {
					gotDetail, ok := s.Detail[k]
					if !ok || !strings.Contains(fmt.Sprint(gotDetail), v) {
						t.Fatalf("%s|%s detail[%s] = %v, want contains %q", e.Key, e.Instance, k, gotDetail, v)
					}
				}
			}
		})
	}
}
