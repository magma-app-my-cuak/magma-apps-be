package sms

import (
	"strings"
	"unicode/utf16"
)

const gsmBasic = "@\u00a3$\u00a5\u00e8\u00e9\u00f9\u00ec\u00f2\u00c7\n\u00d8\u00f8\r\u00c5\u00e5\u0394_\u03a6\u0393\u039b\u03a9\u03a0\u03a8\u03a3\u0398\u039e\u00c6\u00e6\u00df\u00c9 !\"#\u00a4%&'()*+,-./0123456789:;<=>?\u00a1ABCDEFGHIJKLMNOPQRSTUVWXYZ\u00c4\u00d6\u00d1\u00dc\u00a7\u00bfabcdefghijklmnopqrstuvwxyz\u00e4\u00f6\u00f1\u00fc\u00e0"
const gsmExtension = "\f^{}\\[~]|\u20ac"

func EstimateSegments(message string) (string, int) {
	widths := make([]int, 0, len(message))
	for _, char := range message {
		switch {
		case strings.ContainsRune(gsmBasic, char):
			widths = append(widths, 1)
		case strings.ContainsRune(gsmExtension, char):
			widths = append(widths, 2)
		default:
			widths = widths[:0]
			for _, char := range message {
				widths = append(widths, utf16.RuneLen(char))
			}
			return "UCS-2", countSegments(widths, 70, 67)
		}
	}
	return "GSM-7", countSegments(widths, 160, 153)
}

func countSegments(widths []int, single, concatenated int) int {
	if len(widths) == 0 {
		return 0
	}
	total := 0
	for _, width := range widths {
		total += width
	}
	if total <= single {
		return 1
	}
	segments, used := 1, 0
	for _, width := range widths {
		if used+width > concatenated {
			segments++
			used = 0
		}
		used += width
	}
	return segments
}
