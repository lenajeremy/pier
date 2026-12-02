package rules

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"pier/internal/alerts"
	"pier/internal/store"
)

// Link is the rule's page in the dashboard.
func Link(r store.Rule) string {
	return "/projects/" + r.Project + "/analytics?view=alerts&rule=" + strconv.FormatInt(r.ID, 10)
}

// EnvWords names where a rule runs: Production, Previews, or both.
func EnvWords(env string) string {
	switch env {
	case "production":
		return "Production"
	case "preview":
		return "Previews"
	}
	return "Production and previews"
}

// what is the rule's value in words, starting a sentence.
func what(r store.Rule) string {
	s := strings.TrimSpace(r.What)
	if s == "" {
		return "The value"
	}
	// "requests a minute" starts with a capital; "p95 response time" stays.
	first, n := utf8.DecodeRuneInString(s)
	second, _ := utf8.DecodeRuneInString(s[n:])
	if unicode.IsLower(first) && !unicode.IsDigit(second) {
		return string(unicode.ToUpper(first)) + s[n:]
	}
	return s
}

// across is how long the value has to stay across, as the end of a
// sentence: " for 5 minutes", or nothing when it fires at once.
func across(r store.Rule) string {
	if r.For <= 0 {
		return ""
	}
	return " for " + alerts.Span(time.Duration(r.For)*time.Second)
}

// Fired is the alert a rule sends when it fires: what the value is, the
// line and for how long.
func Fired(r store.Rule, value *float64, since time.Time) alerts.Event {
	line := Format(r.Threshold, r.Unit)
	summary := what(r) + " has been " + r.Op + " " + line + across(r) + "."
	if value != nil {
		summary = what(r) + " is " + Format(*value, r.Unit) + ", " + r.Op + " " + line + across(r) + "."
	}
	return alerts.Event{
		Kind: alerts.RuleFiring, Key: store.RuleKey(r.ID), Project: r.Project, Rule: r.Name,
		Title: "Firing: " + r.Name, Summary: summary, Env: EnvWords(r.Env), Since: since, Value: value,
		Link: Link(r), Only: r.Channels, At: time.Now(),
	}
}

// Fixed is the alert a rule sends when its value is back: when, after how
// long, and the worst it got.
func Fixed(r store.Rule, inc store.RuleIncident, at time.Time) alerts.Event {
	back := "under"
	if r.Op == Under {
		back = "over"
	}
	summary := "Back " + back + " " + Format(r.Threshold, r.Unit) + " at " + at.Format("15:04 MST") +
		", after " + alerts.Span(at.Sub(inc.FiredAt)) + ". " + worstWord(r) + " was " + Format(inc.Peak, r.Unit) + "."
	peak := inc.Peak
	return alerts.Event{
		Kind: alerts.RuleRecovered, Key: store.RuleKey(r.ID), Project: r.Project, Rule: r.Name,
		Title: "Fixed: " + r.Name, Summary: summary, Env: EnvWords(r.Env), Value: &peak,
		Link: Link(r), Only: r.Channels, At: at, Timed: true,
	}
}

// worstWord names the worst value an incident reached: the peak over a
// line, the lowest under one.
func worstWord(r store.Rule) string {
	if r.Op == Under {
		return "The lowest"
	}
	return "The peak"
}

// Format writes a value in its unit, short: 3.7 s, 512 MB, 5%, 12/s.
func Format(v float64, unit string) string {
	switch unit {
	case "seconds":
		return duration(v)
	case "milliseconds":
		return duration(v / 1e3)
	case "microseconds":
		return duration(v / 1e6)
	case "nanoseconds":
		return duration(v / 1e9)
	case "bytes":
		return bytes(v)
	case "ratio":
		return trim(v*100, 2) + "%"
	case "percent":
		return trim(v, 2) + "%"
	case "per second":
		return number(v) + "/s"
	}
	return number(v)
}

func trim(v float64, places int) string {
	p := math.Pow(10, float64(places))
	return strconv.FormatFloat(math.Round(v*p)/p, 'f', -1, 64)
}

func duration(s float64) string {
	a := math.Abs(s)
	switch {
	case a == 0:
		return "0 s"
	case a < 1:
		return trim(s*1000, 1) + " ms"
	case a < 60:
		return trim(s, 2) + " s"
	case a < 3600:
		return trim(s/60, 1) + " min"
	}
	return trim(s/3600, 1) + " h"
}

func bytes(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e9:
		return trim(v/1e9, 1) + " GB"
	case a >= 1e6:
		return trim(v/1e6, 0) + " MB"
	case a >= 1e3:
		return trim(v/1e3, 0) + " KB"
	}
	return trim(v, 0) + " bytes"
}

func number(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e9:
		return trim(v/1e9, 1) + "G"
	case a >= 1e6:
		return trim(v/1e6, 1) + "M"
	case a >= 1e4:
		return trim(v/1e3, 1) + "k"
	case a >= 100:
		return trim(v, 0)
	}
	return trim(v, 2)
}
