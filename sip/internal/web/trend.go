package web

import (
	"sort"

	"sip/internal/model"
)

type trendPoint struct {
	Label  string
	Height int
	Value  float64
}

type trendSeries struct {
	Key      model.ItemKey
	Instance string
	Unit     string
	Latest   float64
	Points   []trendPoint
}

type trendKey struct {
	key      model.ItemKey
	instance string
}

// buildTrends 把小时 rollup 转成 0-100 高度的条形图数据。
func buildTrends(metrics []model.MetricHourly) []trendSeries {
	order := []trendKey{}
	by := map[trendKey][]model.MetricHourly{}
	for _, m := range metrics {
		k := trendKey{key: m.ItemKey, instance: m.Instance}
		if _, ok := by[k]; !ok {
			order = append(order, k)
		}
		by[k] = append(by[k], m)
	}

	out := make([]trendSeries, 0, len(order))
	for _, k := range order {
		list := by[k]
		max := 0.0
		for _, m := range list {
			if m.Avg > max {
				max = m.Avg
			}
		}
		points := make([]trendPoint, 0, len(list))
		for _, m := range list {
			height := 0
			if max > 0 {
				height = int(m.Avg / max * 100)
				if height < 2 && m.Avg > 0 {
					height = 2
				}
			}
			points = append(points, trendPoint{
				Label:  m.HourTS.Format("01-02 15:04"),
				Height: height,
				Value:  m.Avg,
			})
		}
		latest := 0.0
		if len(list) > 0 {
			latest = list[len(list)-1].Avg
		}
		out = append(out, trendSeries{Key: k.key, Instance: k.instance, Unit: k.key.Unit(), Latest: latest, Points: points})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key == out[j].Key {
			return out[i].Instance < out[j].Instance
		}
		return out[i].Key < out[j].Key
	})
	return out
}
