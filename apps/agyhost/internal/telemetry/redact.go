package telemetry

import (
	"regexp"
	"strings"
)

var (
	tokenPattern = regexp.MustCompile(`(?i)(token|authorization|secret|password)\s*[:=]\s*\S+`)
	pathPattern  = regexp.MustCompile(`[A-Za-z]:\\Users\\[^\\\s]+`)
)

func Redact(s string) string {
	s = tokenPattern.ReplaceAllString(s, "$1: [REDACTED]")
	s = pathPattern.ReplaceAllString(s, "C:\\Users\\[REDACTED]")
	return strings.TrimSpace(s)
}
