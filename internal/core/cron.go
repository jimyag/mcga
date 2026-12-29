package core

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

var cronMacros = map[string][2]string{
	"@yearly":   {"每年 1 月 1 日 00:00 执行", "At 00:00 on January 1 every year"},
	"@annually": {"每年 1 月 1 日 00:00 执行", "At 00:00 on January 1 every year"},
	"@monthly":  {"每月 1 日 00:00 执行", "At 00:00 on day 1 of every month"},
	"@weekly":   {"每周日 00:00 执行", "At 00:00 every Sunday"},
	"@daily":    {"每天 00:00 执行", "At 00:00 every day"},
	"@midnight": {"每天 00:00 执行", "At 00:00 every day"},
	"@hourly":   {"每小时整点执行", "At the start of every hour"},
	"@reboot":   {"系统重启后执行一次", "Once after the system starts"},
}

type cronField struct {
	labelZh, labelEn string
	unit             string // Chinese
	one, many        string // English
	zh, en           []string
}

var cronFields = []cronField{
	{labelZh: "秒", labelEn: "Second", unit: "秒", one: "second", many: "seconds"},
	{labelZh: "分钟", labelEn: "Minute", unit: "分钟", one: "minute", many: "minutes"},
	{labelZh: "小时", labelEn: "Hour", unit: "小时", one: "hour", many: "hours"},
	{labelZh: "日期", labelEn: "Day", unit: "天", one: "day", many: "days"},
	{
		labelZh: "月份", labelEn: "Month", unit: "月", one: "month", many: "months",
		zh: strings.Split(",1月,2月,3月,4月,5月,6月,7月,8月,9月,10月,11月,12月", ","),
		en: strings.Split(",Jan,Feb,Mar,Apr,May,Jun,Jul,Aug,Sep,Oct,Nov,Dec", ","),
	},
	{
		labelZh: "星期", labelEn: "Weekday", unit: "周", one: "day of the week", many: "days of the week",
		zh: strings.Split("周日,周一,周二,周三,周四,周五,周六", ","),
		en: strings.Split("Sun,Mon,Tue,Wed,Thu,Fri,Sat", ","),
	},
}

func parseCron(in input) (string, string, bool) {
	if m, ok := cronMacros[in.text]; ok {
		return in.Tr(m[0], m[1]), "", true
	}
	values := strings.Fields(in.text)
	if len(values) != 5 && len(values) != 6 {
		return "", "", false
	}
	fields := cronFields[6-len(values):]
	lines := make([]string, len(values))
	explained := make([]string, len(values))
	for i, v := range values {
		if !isCronField(v) {
			return "", "", false
		}
		explained[i] = fields[i].explain(in.Lang, v)
		lines[i] = in.label(fields[i].labelZh, fields[i].labelEn, explained[i])
	}
	last := explained[len(explained)-4:] // hour, day, month, weekday
	return strings.Join([]string{last[2], last[1], last[0]}, in.Tr("，", ", ")), joined(lines...), true
}

// isCronField rejects a lone "-" or ",": that is punctuation, as in "138 - 1234 - 5678".
func isCronField(v string) bool {
	meaning := false
	for _, r := range v {
		switch {
		case unicode.IsDigit(r) || strings.ContainsRune("*?LW", r):
			meaning = true
		case !strings.ContainsRune("-/,#", r):
			return false
		}
	}
	return meaning
}

func (f cronField) explain(l Lang, v string) string {
	if v == "*" || v == "?" {
		return l.Tr("每"+f.unit, "every "+f.one)
	}
	if step, ok := strings.CutPrefix(v, "*/"); ok {
		return l.Tr(fmt.Sprintf("每 %s %s", step, f.unit), fmt.Sprintf("every %s %s", step, f.many))
	}
	span, step, stepped := strings.Cut(v, "/")
	if from, to, ok := strings.Cut(span, "-"); ok && from != "" && to != "" {
		from, to = f.name(l, from), f.name(l, to)
		if stepped {
			return l.Tr(fmt.Sprintf("%s 到 %s 每隔 %s", from, to, step), fmt.Sprintf("every %s from %s to %s", step, from, to))
		}
		return l.Tr(from+" 到 "+to, from+" to "+to)
	}
	if strings.Contains(v, ",") {
		var names []string
		for part := range strings.SplitSeq(v, ",") {
			if part != "" {
				names = append(names, f.name(l, part))
			}
		}
		return strings.Join(names, l.Tr("、", ", "))
	}
	return f.name(l, v)
}

func (f cronField) name(l Lang, v string) string {
	names := f.zh
	if l == En {
		names = f.en
	}
	if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(names) && names[i] != "" {
		return names[i]
	}
	return v
}
