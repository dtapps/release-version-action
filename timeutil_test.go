package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestLocalLocationUsesTimezoneOrFallsBackToUTC(t *testing.T) {
	t.Setenv("TZ", "Asia/Shanghai")
	if got := localLocation().String(); got != "Asia/Shanghai" {
		t.Fatalf("localLocation() = %q", got)
	}

	t.Setenv("TZ", "UTC")
	if got := localLocation(); got != time.UTC {
		t.Fatalf("localLocation() = %q, want UTC", got)
	}

	t.Setenv("TZ", "Invalid/Timezone")
	if got := localLocation(); got != time.UTC {
		t.Fatalf("localLocation() = %q, want UTC", got)
	}
}

func TestFormatTimestampVersionUsesLocation(t *testing.T) {
	t.Setenv("TZ", "Asia/Shanghai")
	now := time.Date(2026, 4, 7, 6, 49, 38, 0, time.UTC)
	if got := formatTimestampVersion(now); got != "v20260407144938" {
		t.Fatalf("formatTimestampVersion() = %q, want v20260407144938", got)
	}
}

func TestDisplayTimeUsesLocalTimezone(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	if got := displayTime("2024-01-01T20:00:00Z", location); got != "2024-01-02" {
		t.Fatalf("displayTime() = %q, want 2024-01-02", got)
	}
	if got := displayTime("2024-01-01", location); got != "2024-01-01" {
		t.Fatalf("displayTime() = %q, want 2024-01-01", got)
	}
	if got := displayTime("not-a-valid-time", location); got != "not-a-vali" {
		t.Fatalf("displayTime() = %q, want first 10 chars", got)
	}
	if got := displayTime("bad", location); got != "bad" {
		t.Fatalf("displayTime() = %q, want original value", got)
	}
}

func TestPrintTimeInfo(t *testing.T) {
	t.Setenv("TZ", "Asia/Shanghai")
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}

	before := time.Now().In(location).Add(-time.Second)
	var output bytes.Buffer
	printTimeInfo(&output)
	after := time.Now().In(location).Add(time.Second)

	const prefix = "当前时间: "
	const suffix = "，时区: Asia/Shanghai (+08:00)\n"
	text := output.String()
	if !strings.HasPrefix(text, prefix) || !strings.HasSuffix(text, suffix) {
		t.Fatalf("output = %q, want current time and Asia/Shanghai (+08:00)", text)
	}
	timeText := strings.TrimSuffix(strings.TrimPrefix(text, prefix), suffix)
	printed, err := time.ParseInLocation(time.DateTime, timeText, location)
	if err != nil {
		t.Fatalf("parse printed time %q: %v", timeText, err)
	}
	if printed.Before(before) || printed.After(after) {
		t.Fatalf("printed time = %s, want between %s and %s", printed, before, after)
	}
}
