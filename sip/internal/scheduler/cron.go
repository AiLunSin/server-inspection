package scheduler

import (
	"fmt"
	"strings"
	"time"
)

// CronSpec 是 5 段 cron 表达式（分 时 日 月 周）。
type CronSpec struct {
	minute  map[int]bool
	hour    map[int]bool
	dom     map[int]bool
	month   map[int]bool
	dow     map[int]bool
	domStar bool
	dowStar bool
}

// ParseCron 解析 5 段 cron；支持 *、*/n、a-b、a-b/n、列表。
func ParseCron(expr string) (*CronSpec, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron 需要 5 段: %q", expr)
	}
	minute, _, err := parseField(fields[0], 0, 59)
	if err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	hour, _, err := parseField(fields[1], 0, 23)
	if err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	dom, domStar, err := parseField(fields[2], 1, 31)
	if err != nil {
		return nil, fmt.Errorf("dom: %w", err)
	}
	month, _, err := parseField(fields[3], 1, 12)
	if err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	dow, dowStar, err := parseField(fields[4], 0, 7)
	if err != nil {
		return nil, fmt.Errorf("dow: %w", err)
	}
	if dow[7] {
		dow[0] = true
		delete(dow, 7)
	}
	return &CronSpec{minute: minute, hour: hour, dom: dom, month: month, dow: dow, domStar: domStar, dowStar: dowStar}, nil
}

func parseField(field string, min, max int) (map[int]bool, bool, error) {
	out := map[int]bool{}
	star := field == "*"
	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return nil, false, fmt.Errorf("空字段")
		}
		step := 1
		rangePart := part
		if i := strings.IndexByte(part, '/'); i >= 0 {
			rangePart = part[:i]
			var err error
			step, err = parseInt(part[i+1:])
			if err != nil || step <= 0 {
				return nil, false, fmt.Errorf("非法步长 %q", part)
			}
		}
		start, end := min, max
		if rangePart != "*" {
			if i := strings.IndexByte(rangePart, '-'); i >= 0 {
				var err error
				start, err = parseInt(rangePart[:i])
				if err != nil {
					return nil, false, fmt.Errorf("非法起点 %q", rangePart)
				}
				end, err = parseInt(rangePart[i+1:])
				if err != nil {
					return nil, false, fmt.Errorf("非法终点 %q", rangePart)
				}
			} else {
				v, err := parseInt(rangePart)
				if err != nil {
					return nil, false, fmt.Errorf("非法值 %q", rangePart)
				}
				start = v
				end = v
				if step > 1 {
					end = max
				}
			}
		}
		if start < min || end > max || start > end {
			return nil, false, fmt.Errorf("越界 %q (允许 %d-%d)", part, min, max)
		}
		for v := start; v <= end; v += step {
			out[v] = true
		}
	}
	if len(out) == 0 {
		return nil, false, fmt.Errorf("空集合")
	}
	return out, star, nil
}

func parseInt(s string) (int, error) {
	v := 0
	if s == "" {
		return 0, fmt.Errorf("空数字")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("非数字 %q", s)
		}
		v = v*10 + int(r-'0')
	}
	return v, nil
}

// Next 返回严格晚于 after 的下一个触发点。
func (c *CronSpec) Next(after time.Time) time.Time {
	t := after.Truncate(time.Minute).Add(time.Minute)
	limit := after.AddDate(5, 0, 0)
	for t.Before(limit) {
		if !c.month[int(t.Month())] {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !c.dayMatches(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !c.hour[t.Hour()] {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}
		if !c.minute[t.Minute()] {
			t = t.Add(time.Minute)
			continue
		}
		return t
	}
	return time.Time{}
}

func (c *CronSpec) dayMatches(t time.Time) bool {
	dom := c.dom[t.Day()]
	dow := c.dow[int(t.Weekday())]
	if c.domStar && c.dowStar {
		return true
	}
	if c.domStar {
		return dow
	}
	if c.dowStar {
		return dom
	}
	return dom || dow
}
