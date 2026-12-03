package scheduler

import (
	"fmt"
	"time"

	"sip/internal/model"
)

// Schedule 是任务的触发计划：固定间隔或 cron。
type Schedule struct {
	Interval time.Duration
	Cron     *CronSpec
	Loc      *time.Location
}

// FromTask 根据任务配置生成 Schedule。
func FromTask(t model.Task) (Schedule, error) {
	loc := time.Local
	if t.Timezone != "" {
		l, err := time.LoadLocation(t.Timezone)
		if err != nil {
			return Schedule{}, fmt.Errorf("未知时区 %q: %w", t.Timezone, err)
		}
		loc = l
	}
	if t.Interval != "" {
		d, err := time.ParseDuration(t.Interval)
		if err != nil || d <= 0 {
			return Schedule{}, fmt.Errorf("非法周期 %q", t.Interval)
		}
		return Schedule{Interval: d, Loc: loc}, nil
	}
	if t.Cron != "" {
		spec, err := ParseCron(t.Cron)
		if err != nil {
			return Schedule{}, err
		}
		return Schedule{Cron: spec, Loc: loc}, nil
	}
	return Schedule{}, fmt.Errorf("任务 %q 缺少 cron/interval", t.ID)
}

// Next 返回严格晚于 after 的下一个计划时间。间隔调度基于计划时间链，避免漂移。
func (s Schedule) Next(after time.Time) time.Time {
	if s.Interval > 0 {
		return after.Add(s.Interval)
	}
	if s.Cron == nil {
		return time.Time{}
	}
	loc := s.Loc
	if loc == nil {
		loc = time.Local
	}
	return s.Cron.Next(after.In(loc)).In(loc)
}

// CatchUpSeries 把落后于 now 的计划时间快进到未来，返回被跳过的触发点。
func (s Schedule) CatchUpSeries(next, now time.Time) (time.Time, []time.Time) {
	var skipped []time.Time
	for !next.After(now) {
		skipped = append(skipped, next)
		next = s.Next(next)
		if len(skipped) > 100000 {
			break
		}
	}
	return next, skipped
}

// CatchUp 返回快进后的时间与跳过数量。
func (s Schedule) CatchUp(next, now time.Time) (time.Time, int) {
	next, skipped := s.CatchUpSeries(next, now)
	return next, len(skipped)
}
