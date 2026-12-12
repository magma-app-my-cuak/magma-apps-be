package family_test

import (
	"math"
	"strings"
	"testing"

	"github.com/magma-apps/magma-apps-be/internal/app/family/validate"
)

func TestTrimmedRuneRange(t *testing.T) {
	if got, ok := validate.TrimmedRuneRange("  Keluarga Andi  ", 1, 100); !ok || got != "Keluarga Andi" {
		t.Fatalf("unexpected result: %q, %v", got, ok)
	}
	if got, ok := validate.TrimmedRuneRange("   ", 1, 100); ok || got != "" {
		t.Fatalf("expected blank string rejected, got %q, %v", got, ok)
	}
	if _, ok := validate.TrimmedRuneRange("Bad\x00Name", 1, 100); ok {
		t.Fatal("expected NUL byte rejected")
	}
	if _, ok := validate.TrimmedRuneRange(string([]byte{0xff, 0xfe}), 1, 100); ok {
		t.Fatal("expected invalid UTF-8 rejected")
	}
	// 100 multi-byte runes should pass; 101 should fail.
	r100 := strings.Repeat("é", 100)
	if got, ok := validate.TrimmedRuneRange(r100, 1, 100); !ok || got != r100 {
		t.Fatalf("expected 100 multi-byte runes to pass, got ok=%v", ok)
	}
	if _, ok := validate.TrimmedRuneRange(r100+"é", 1, 100); ok {
		t.Fatal("expected 101 runes rejected")
	}
}

func TestOptionalTrimmedRuneMax(t *testing.T) {
	if got, ok := validate.OptionalTrimmedRuneMax(nil, 140); !ok || got != nil {
		t.Fatalf("expected nil pass-through, got %v, %v", got, ok)
	}
	blank := "   \t  "
	if got, ok := validate.OptionalTrimmedRuneMax(&blank, 140); !ok || got != nil {
		t.Fatalf("expected blank normalized to nil, got %v, %v", got, ok)
	}
	nul := "halo\x00"
	if _, ok := validate.OptionalTrimmedRuneMax(&nul, 140); ok {
		t.Fatal("expected NUL byte rejected")
	}
	r140 := strings.Repeat("🙏", 140)
	if got, ok := validate.OptionalTrimmedRuneMax(&r140, 140); !ok || got == nil || *got != r140 {
		t.Fatalf("expected 140 emoji runes accepted, got ok=%v", ok)
	}
	r141 := r140 + "!"
	if _, ok := validate.OptionalTrimmedRuneMax(&r141, 140); ok {
		t.Fatal("expected 141 runes rejected")
	}
}

func TestNormalizeInviteCode(t *testing.T) {
	if got, ok := validate.NormalizeInviteCode("  ab23cd45 "); !ok || got != "AB23CD45" {
		t.Fatalf("expected uppercased trimmed code, got %q, %v", got, ok)
	}
	for _, bad := range []string{"abc", "AB 23", "ab\t23", strings.Repeat("A", 17), "ab\x00cd"} {
		if _, ok := validate.NormalizeInviteCode(bad); ok {
			t.Fatalf("expected %q rejected", bad)
		}
	}
}

func TestValidCoordinatesAndRadiusM(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	if !validate.ValidCoordinates(f(-90), f(-180)) || !validate.ValidCoordinates(f(90), f(180)) {
		t.Fatal("expected boundary coordinates valid")
	}
	for _, tc := range [][2]*float64{
		{nil, f(100)},
		{f(-7), nil},
		{f(math.NaN()), f(107)},
		{f(-7), f(math.Inf(1))},
		{f(-90.1), f(107)},
		{f(90.1), f(107)},
		{f(-7), f(-180.1)},
		{f(-7), f(180.1)},
	} {
		if validate.ValidCoordinates(tc[0], tc[1]) {
			t.Fatalf("expected invalid coordinates rejected: %v, %v", tc[0], tc[1])
		}
	}

	if got, ok := validate.ValidRadiusM(nil, 100, 50000); !ok || got != 100 {
		t.Fatalf("expected default 100, got %v, %v", got, ok)
	}
	if got, ok := validate.ValidRadiusM(f(50000), 100, 50000); !ok || got != 50000 {
		t.Fatalf("expected max 50000 accepted, got %v, %v", got, ok)
	}
	for _, bad := range []*float64{f(0), f(-1), f(50000.1), f(math.NaN()), f(math.Inf(-1))} {
		if _, ok := validate.ValidRadiusM(bad, 100, 50000); ok {
			t.Fatalf("expected invalid radius %v rejected", *bad)
		}
	}
}

func TestParsePositiveIntRangeAndEnums(t *testing.T) {
	if got, ok := validate.ParsePositiveIntRange("", 50, 1, 100); !ok || got != 50 {
		t.Fatalf("expected default 50, got %d, %v", got, ok)
	}
	if got, ok := validate.ParsePositiveIntRange("100", 50, 1, 100); !ok || got != 100 {
		t.Fatalf("expected 100, got %d, %v", got, ok)
	}
	for _, bad := range []string{"0", "-5", "101", "abc"} {
		if _, ok := validate.ParsePositiveIntRange(bad, 50, 1, 100); ok {
			t.Fatalf("expected %q rejected", bad)
		}
	}

	for _, cat := range []string{"assembly_point", "home", "shelter", "hospital", "school", "office", "parents_house", "other"} {
		if !validate.ValidPlaceCategory(cat) {
			t.Fatalf("expected category %q valid", cat)
		}
	}
	if validate.ValidPlaceCategory("restaurant") {
		t.Fatal("expected unknown category rejected")
	}

	if !validate.ValidFamilyRole("coordinator") || !validate.ValidFamilyRole("member") || validate.ValidFamilyRole("admin") {
		t.Fatal("unexpected ValidFamilyRole result")
	}
}
