package common_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
)

func TestIdentifiersAndNormalization(t *testing.T) {
	t.Parallel()
	valid := []string{"usr_123", "tenant_south", "A-b_c", "zone001"}
	for _, value := range valid {
		value := value
		t.Run("valid_"+value, func(t *testing.T) {
			t.Parallel()
			if !common.ValidID(value) {
				t.Fatalf("expected %q to be valid", value)
			}
		})
	}
	invalid := []string{"", "a", "two words", "_leading", "x!bad", strings.Repeat("x", 65)}
	for _, value := range invalid {
		value := value
		t.Run("invalid_"+value, func(t *testing.T) {
			t.Parallel()
			if common.ValidID(value) {
				t.Fatalf("expected %q to be invalid", value)
			}
		})
	}
	if got := common.NormalizeCode(" gd-zj "); got != "GD-ZJ" {
		t.Fatalf("code = %q", got)
	}
	if got := common.NormalizeText("  severe\n  rain  response "); got != "severe rain response" {
		t.Fatalf("text = %q", got)
	}
	id, err := common.NewID("plan")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(id, "plan_") || !common.ValidID(id) {
		t.Fatalf("generated id = %q", id)
	}
}

func TestWindowValidationContainmentAndOverlap(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	window := common.Window{StartsAt: start, EndsAt: start.Add(72 * time.Hour)}
	if err := window.Validate(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		value time.Time
		want  bool
	}{
		{"start inclusive", start, true},
		{"middle", start.Add(12 * time.Hour), true},
		{"end exclusive", start.Add(72 * time.Hour), false},
		{"before", start.Add(-time.Nanosecond), false},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := window.Contains(test.value); got != test.want {
				t.Fatalf("contains = %v, want %v", got, test.want)
			}
		})
	}
	overlaps := []struct {
		name  string
		other common.Window
		want  bool
	}{
		{"inside", common.Window{StartsAt: start.Add(time.Hour), EndsAt: start.Add(2 * time.Hour)}, true},
		{"left overlap", common.Window{StartsAt: start.Add(-time.Hour), EndsAt: start.Add(time.Hour)}, true},
		{"right overlap", common.Window{StartsAt: start.Add(71 * time.Hour), EndsAt: start.Add(73 * time.Hour)}, true},
		{"touching end", common.Window{StartsAt: start.Add(72 * time.Hour), EndsAt: start.Add(73 * time.Hour)}, false},
		{"before", common.Window{StartsAt: start.Add(-2 * time.Hour), EndsAt: start.Add(-time.Hour)}, false},
	}
	for _, test := range overlaps {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := window.Overlaps(test.other); got != test.want {
				t.Fatalf("overlap = %v, want %v", got, test.want)
			}
		})
	}
	for _, invalid := range []common.Window{{}, {StartsAt: start, EndsAt: start}, {StartsAt: start, EndsAt: start.Add(-time.Second)}} {
		if !errors.Is(invalid.Validate(), common.ErrInvalid) {
			t.Fatalf("expected invalid window: %#v", invalid)
		}
	}
}

func TestOperationAndValidationErrorsPreserveClassification(t *testing.T) {
	t.Parallel()
	base := errors.New("database offline")
	wrapped := common.Wrap("load", "plan", "plan_123", base)
	if !errors.Is(wrapped, base) {
		t.Fatal("operation wrapper lost cause")
	}
	if !strings.Contains(wrapped.Error(), "load plan plan_123") {
		t.Fatalf("message = %q", wrapped.Error())
	}
	if common.Wrap("load", "plan", "plan_123", nil) != nil {
		t.Fatal("nil cause should remain nil")
	}
	validation := &common.ValidationError{Violations: []common.FieldViolation{{Field: "capacity", Message: "must be positive"}}}
	if !errors.Is(validation, common.ErrInvalid) {
		t.Fatal("validation should unwrap to invalid")
	}
	if !strings.Contains(validation.Error(), "capacity") {
		t.Fatalf("validation message = %q", validation.Error())
	}
}
