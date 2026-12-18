package diag

import (
	"errors"
	"fmt"
	"testing"
)

func TestLevelOf(t *testing.T) {
	for _, tc := range []struct {
		err   error
		level Level
		msg   string
	}{
		{Note("wrong type %s", "string"), LevelNote, "wrong type string"},
		{Warn("negative"), LevelWarning, "negative"},
		{Fail("cannot parse %q", "abc"), LevelError, `cannot parse "abc"`},
		{errors.New("boom"), LevelError, "boom"},
		// wrapping keeps the level, and adds to the message
		{fmt.Errorf("context: %w", Note("inner")), LevelNote, "context: inner"},
	} {
		if level := LevelOf(tc.err); level != tc.level || tc.err.Error() != tc.msg {
			t.Errorf("%v: got level %v, want %v, %q", tc.err, level, tc.level, tc.msg)
		}
		if IsHalt(tc.err) {
			t.Errorf("%v: must not halt", tc.err)
		}
	}
}

func TestHalt(t *testing.T) {
	cause := errors.New("cause")
	err := fmt.Errorf("wrapped: %w", &Halt{Err: cause})
	if !IsHalt(err) || !errors.Is(err, cause) {
		t.Errorf("%v: want a halt that unwraps to its cause", err)
	}
	if !IsHalt(Haltf("stop")) || Haltf("stop %d", 1).Error() != "stop 1" {
		t.Error("Haltf")
	}
}

func TestPolicy(t *testing.T) {
	var zero Policy
	if zero.Records(LevelWarning) || !zero.Records(LevelError) {
		t.Error("the zero policy must record errors only")
	}
	if zero.Fails(LevelError) {
		t.Error("the zero policy must never abort")
	}

	p := Policy{MinLevel: LevelNote, FailOn: LevelWarning}
	if !p.Records(LevelNote) || p.Fails(LevelNote) || !p.Fails(LevelWarning) || !p.Fails(LevelError) {
		t.Errorf("%+v: wrong thresholds", p)
	}
}

func TestSink(t *testing.T) {
	s := Sink{Policy: Policy{FailOn: LevelError}}
	if err := s.Report(Diagnostic{Level: LevelNote}); err != nil || len(s.Diagnostics) != 0 {
		t.Errorf("a note below MinLevel: got %v, %v", err, s.Diagnostics)
	}
	var abort *AbortError
	err := s.Report(Diagnostic{Level: LevelError, Message: "m"})
	if !IsHalt(err) || !errors.As(err, &abort) || abort.Diagnostic.Message != "m" {
		t.Errorf("an error at FailOn: got %v, want a Halt wrapping an *AbortError", err)
	}

	for _, tc := range []struct {
		limit, recorded, dropped int
	}{
		{0, DefaultLimit, 2}, // the default
		{3, 3, DefaultLimit - 1},
		{-1, DefaultLimit + 2, 0}, // no limit
	} {
		s = Sink{Policy: Policy{Limit: tc.limit}}
		for range DefaultLimit + 2 {
			_ = s.Report(Diagnostic{Level: LevelError})
		}
		if len(s.Diagnostics) != tc.recorded || s.Dropped != tc.dropped {
			t.Errorf("limit %d: got %d recorded, %d dropped, want %d, %d",
				tc.limit, len(s.Diagnostics), s.Dropped, tc.recorded, tc.dropped)
		}
	}
}
