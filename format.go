package main

import (
	"fmt"
	"strings"
	"time"
)

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func formatBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 || v >= 100 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// exactNum writes every digit, grouped by thousands.
func exactNum(n int64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	s := fmt.Sprint(n)
	var b strings.Builder
	b.Grow(len(s) + len(s)/3)
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return sign + b.String()
}

func clock(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.Format("15:04")
}

// whenLabel shows the time of day for today, a date for older events, so
// a timeline that spans weeks or months stays unambiguous.
func whenLabel(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	now := time.Now()
	y, m, d := at.Date()
	ny, nm, nd := now.Date()
	if y == ny && m == nm && d == nd {
		return at.Format("15:04")
	}
	if y == ny {
		return at.Format("Jan 2")
	}
	return at.Format("Jan 2, 2006")
}

func dateTime(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	return at.Format("Jan 2, 15:04")
}

func relTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	d := time.Since(at)
	switch {
	case d < 45*time.Second:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return at.Format("Jan 2")
}

func spanLabel(start, end time.Time) string {
	if start.IsZero() || end.IsZero() || !end.After(start) {
		return "—"
	}
	d := end.Sub(start)
	if d < time.Minute {
		return "<1m"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 24 {
		return fmt.Sprintf("%dd %dh", h/24, h%24)
	}
	return fmt.Sprintf("%dh %02dm", h, m)
}

func cwdName(p string) string {
	p = strings.TrimSuffix(strings.TrimSpace(p), "/")
	if i := strings.LastIndex(p, "/"); i >= 0 && i+1 < len(p) {
		return p[i+1:]
	}
	return p
}

func codeAgent(kind string) string {
	codes := map[string]string{
		AgentClaude:      "CL",
		AgentCodex:       "CX",
		AgentGemini:      "GM",
		AgentCursor:      "CR",
		AgentOMP:         "OM",
		AgentCopilot:     "GH",
		AgentOpenCode:    "OC",
		AgentContinue:    "CT",
		AgentCline:       "CN",
		AgentAntigravity: "AG",
	}
	if code, ok := codes[kind]; ok {
		return code
	}
	if len(kind) >= 2 {
		return strings.ToUpper(kind[:2])
	}
	return strings.ToUpper(kind)
}
