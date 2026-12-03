package glob

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, subj string
		want          bool
	}{
		{"*test", "this is a match test", true},
		{"test*", "this is a match test", false},
		{"*.go", "main.go", true},
		{"*.go", "pkg/main.go", false},
		{"**/.env", ".env", true},
		{"**/.env", "config/.env", true},
		{"**/.env", "a/b/c/.env", true},
		{"**/.env", "/abs/path/.env", true},
		{"**/.env", "a/b/.env.local", false},
		{"**/.env*", "a/b/.env.local", true},
		{"src/**", "src", true},
		{"src/**", "src/a/b.go", true},
		{"src/**", "lib/a.go", false},
		{"src/**/*.go", "src/main.go", true},
		{"src/**/*.go", "src/a/b/main.go", true},
		{"src/**/*.go", "src/a/b/main.rs", false},
		{"a/**/b/**/c", "a/b/c", true},
		{"a/**/b/**/c", "a/x/b/y/z/c", true},
		{"a/**/b/**/c", "a/x/y/c", false},
		{"**", "", true},
		{"**", "anything/at/all", true},
		{"**/**/x", "x", true},
		{"a?c/[0-9]", "abc/7", true},
		{"a?c/[0-9]", "a/c/7", false},
		{`\*`, "*", true},
	}
	for _, c := range cases {
		got, err := match(c.pattern, c.subj)
		if err != nil {
			t.Errorf("match(%q, %q): unexpected error %v", c.pattern, c.subj, err)
			continue
		}
		if got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.pattern, c.subj, got, c.want)
		}
	}
}

func TestMatchBadPattern(t *testing.T) {
	// the malformed segment is never reached by matching, but must still error
	if _, err := match("nope/[", "x"); err == nil {
		t.Error("expected error for malformed pattern")
	}
}
