package version

import (
	"os"
	"strings"
	"time"
)

// LocalLocation 优先使用 TZ，其次使用系统本地时区，均不可用时回退 UTC。
func LocalLocation() *time.Location {
	if name := strings.TrimSpace(os.Getenv("TZ")); name != "" {
		if location, err := time.LoadLocation(strings.TrimPrefix(name, ":")); err == nil {
			return location
		}
		return time.UTC
	}
	if time.Local != nil {
		return time.Local
	}
	return time.UTC
}

// FormatTimestampVersion 按本地时区生成 vYYYYMMDDHHmmss 版本号。
func FormatTimestampVersion(now time.Time) string {
	return "v" + now.In(LocalLocation()).Format("20060102150405")
}

// ParseCreatedAt 按指定时区解析时间，无法解析时返回 false。
func ParseCreatedAt(value string, location *time.Location) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	for _, layout := range []string{time.DateTime, time.DateOnly} {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// DisplayTime 将时间转换为指定时区并格式化为日期。
func DisplayTime(value string, location *time.Location) string {
	if parsed, ok := ParseCreatedAt(value, location); ok {
		return parsed.In(location).Format(time.DateOnly)
	}
	if len(value) > 10 {
		return value[:10]
	}
	return value
}
