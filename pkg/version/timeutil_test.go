package version

import (
	"testing"
	"time"
)

func TestLocalLocationUsesTimezoneOrFallsBackToUTC(t *testing.T) {
	t.Setenv("TZ", "Asia/Shanghai")
	if got := LocalLocation().String(); got != "Asia/Shanghai" {
		t.Fatalf("LocalLocation() = %q", got)
	}

	t.Setenv("TZ", "UTC")
	if got := LocalLocation(); got != time.UTC {
		t.Fatalf("LocalLocation() = %q, want UTC", got)
	}

	t.Setenv("TZ", "Invalid/Timezone")
	if got := LocalLocation(); got != time.UTC {
		t.Fatalf("LocalLocation() = %q, want UTC", got)
	}
}

func TestFormatTimestampVersionUsesLocation(t *testing.T) {
	t.Setenv("TZ", "Asia/Shanghai")
	now := time.Date(2026, 4, 7, 6, 49, 38, 0, time.UTC)
	if got := FormatTimestampVersion(now); got != "v20260407144938" {
		t.Fatalf("FormatTimestampVersion() = %q, want v20260407144938", got)
	}
}

func TestDisplayTimeUsesLocalTimezone(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	if got := DisplayTime("2024-01-01T20:00:00Z", location); got != "2024-01-02" {
		t.Fatalf("DisplayTime() = %q, want 2024-01-02", got)
	}
	if got := DisplayTime("2024-01-01", location); got != "2024-01-01" {
		t.Fatalf("DisplayTime() = %q, want 2024-01-01", got)
	}
	if got := DisplayTime("not-a-valid-time", location); got != "not-a-vali" {
		t.Fatalf("DisplayTime() = %q, want first 10 chars", got)
	}
	if got := DisplayTime("bad", location); got != "bad" {
		t.Fatalf("DisplayTime() = %q, want original value", got)
	}
}
