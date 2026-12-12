package validate

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func TrimmedRuneRange(raw string, minRunes, maxRunes int) (string, bool) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", false
	}
	trimmed := strings.TrimSpace(raw)
	count := utf8.RuneCountInString(trimmed)
	if count < minRunes || count > maxRunes {
		return "", false
	}
	return trimmed, true
}

func OptionalTrimmedRuneMax(raw *string, maxRunes int) (*string, bool) {
	if raw == nil {
		return nil, true
	}
	if !utf8.ValidString(*raw) || strings.ContainsRune(*raw, 0) {
		return nil, false
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, true
	}
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return nil, false
	}
	return &trimmed, true
}

func NormalizeInviteCode(raw string) (string, bool) {
	trimmed, ok := TrimmedRuneRange(raw, 4, 16)
	if !ok || strings.ContainsAny(trimmed, " \t\r\n") {
		return "", false
	}
	return strings.ToUpper(trimmed), true
}

func ValidCoordinates(lat, lng *float64) bool {
	if lat == nil || lng == nil {
		return false
	}
	if math.IsNaN(*lat) || math.IsInf(*lat, 0) || math.IsNaN(*lng) || math.IsInf(*lng, 0) {
		return false
	}
	return *lat >= -90 && *lat <= 90 && *lng >= -180 && *lng <= 180
}

func ValidRadiusM(radius *float64, defaultVal, maxVal float64) (float64, bool) {
	if radius == nil {
		return defaultVal, true
	}
	if math.IsNaN(*radius) || math.IsInf(*radius, 0) || *radius <= 0 || *radius > maxVal {
		return 0, false
	}
	return *radius, true
}

func ParsePositiveIntRange(raw string, defaultVal, minVal, maxVal int) (int, bool) {
	if raw == "" {
		return defaultVal, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < minVal || n > maxVal {
		return 0, false
	}
	return n, true
}

func ValidPlaceCategory(category string) bool {
	switch category {
	case "assembly_point", "home", "shelter", "hospital", "school", "office", "parents_house", "other":
		return true
	default:
		return false
	}
}

func ValidFamilyRole(role string) bool {
	return role == "coordinator" || role == "member"
}
