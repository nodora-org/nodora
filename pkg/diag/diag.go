package diag

import (
	"errors"
	"fmt"
	"strings"
)

type Level uint8

const (
	LevelNote Level = iota + 1
	LevelWarning
	LevelError
)

var levelNames = map[Level]string{
	LevelNote:    "note",
	LevelWarning: "warning",
	LevelError:   "error",
}

func (l Level) String() string {
	if name, ok := levelNames[l]; ok {
		return name
	}
	return fmt.Sprintf("level(%d)", uint8(l))
}

func ParseLevel(s string) (Level, error) {
	for l, name := range levelNames {
		if strings.EqualFold(s, name) {
			return l, nil
		}
	}
	return 0, fmt.Errorf("unknown diagnostic level %q (expected note, warning or error)", s)
}

func (l Level) MarshalText() ([]byte, error) {
	if _, ok := levelNames[l]; !ok {
		return nil, fmt.Errorf("invalid diagnostic level %d", uint8(l))
	}
	return []byte(l.String()), nil
}

func (l *Level) UnmarshalText(text []byte) error {
	parsed, err := ParseLevel(string(text))
	if err != nil {
		return err
	}
	*l = parsed
	return nil
}

type Diagnostic struct {
	Level   Level  `json:"level"`
	Message string `json:"message"`
	Origin  string `json:"origin,omitempty"`
}

func (d Diagnostic) String() string {
	return d.Level.String() + ": " + d.text()
}

func (d Diagnostic) text() string {
	if d.Origin == "" {
		return d.Message
	}
	return d.Origin + ": " + d.Message
}

type Error struct {
	Level Level
	Err   error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func Note(format string, args ...any) error {
	return &Error{Level: LevelNote, Err: fmt.Errorf(format, args...)}
}

func Warn(format string, args ...any) error {
	return &Error{Level: LevelWarning, Err: fmt.Errorf(format, args...)}
}

func Fail(format string, args ...any) error {
	return &Error{Level: LevelError, Err: fmt.Errorf(format, args...)}
}

func LevelOf(err error) Level {
	var e *Error
	if errors.As(err, &e) {
		return e.Level
	}
	return LevelError
}

type Halt struct{ Err error }

func (h *Halt) Error() string { return h.Err.Error() }
func (h *Halt) Unwrap() error { return h.Err }

func Haltf(format string, args ...any) error {
	return &Halt{Err: fmt.Errorf(format, args...)}
}

func IsHalt(err error) bool {
	var h *Halt
	return errors.As(err, &h)
}

type AbortError struct{ Diagnostic Diagnostic }

func (e *AbortError) Error() string { return e.Diagnostic.text() }

type Policy struct {
	MinLevel Level `json:"minLevel,omitempty"`
	FailOn   Level `json:"failOn,omitempty"`
	Limit    int   `json:"limit,omitempty"`
}

const DefaultLimit = 100

func (p Policy) MaxRecorded() int {
	switch {
	case p.Limit == 0:
		return DefaultLimit
	case p.Limit < 0:
		return -1
	}
	return p.Limit
}

func (p Policy) Records(l Level) bool {
	lowest := p.MinLevel
	if lowest == 0 {
		lowest = LevelError
	}
	return l >= lowest
}

func (p Policy) Fails(l Level) bool {
	return p.FailOn != 0 && l >= p.FailOn
}

func (p Policy) Wants(l Level) bool {
	return p.Records(l) || p.Fails(l)
}

type Sink struct {
	Policy      Policy
	Diagnostics []Diagnostic
	Dropped     int
}

func (s *Sink) Report(d Diagnostic) error {
	if s.Policy.Fails(d.Level) {
		return &Halt{Err: &AbortError{Diagnostic: d}}
	}
	if !s.Policy.Records(d.Level) {
		return nil
	}
	if max := s.Policy.MaxRecorded(); max >= 0 && len(s.Diagnostics) >= max {
		s.Dropped++
		return nil
	}
	s.Diagnostics = append(s.Diagnostics, d)
	return nil
}
