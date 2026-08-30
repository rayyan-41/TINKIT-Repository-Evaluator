package schema

import "testing"

func TestNormalizeSeverity(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		// SAST engine inputs.
		{"ERROR", "high"},
		{"WARNING", "medium"},
		{"INFO", "low"},
		{"CRITICAL", "critical"},
		// Case and whitespace tolerance.
		{" error ", "high"},
		{"Warning", "medium"},
		{" critical ", "critical"},
		// Empty and unrecognised yield unknown, never the empty string.
		{"", "unknown"},
		{"bogus", "unknown"},
		{"NONE", "unknown"},
	}
	for _, tc := range cases {
		if got := NormalizeSeverity(tc.input); got != tc.want {
			t.Errorf("NormalizeSeverity(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestNormalizeCVSSSeverity(t *testing.T) {
	cases := []struct {
		score string
		want  string
	}{
		// Critical: 9.0 and above.
		{"9.0", "critical"},
		{"9.8", "critical"},
		{"10.0", "critical"},
		// High: 7.0 to 8.9.
		{"8.9", "high"},
		{"7.0", "high"},
		{"7.5", "high"},
		// Medium: 4.0 to 6.9.
		{"6.9", "medium"},
		{"4.0", "medium"},
		{"5.3", "medium"},
		// Low: above 0, below 4.0.
		{"3.9", "low"},
		{"0.1", "low"},
		{"2.1", "low"},
		// Unknown: zero, negative, empty, unparseable.
		{"0", "unknown"},
		{"0.0", "unknown"},
		{"-1.0", "unknown"},
		{"", "unknown"},
		{"n/a", "unknown"},
		{"CVSS:3.1/AV:N", "unknown"},
	}
	for _, tc := range cases {
		if got := NormalizeCVSSSeverity(tc.score); got != tc.want {
			t.Errorf("NormalizeCVSSSeverity(%q) = %q, want %q", tc.score, got, tc.want)
		}
	}
}

func TestValidSeveritiesExhaustive(t *testing.T) {
	seen := make(map[string]bool)
	for _, s := range ValidSeverities {
		seen[s] = true
	}
	for _, s := range []string{"critical", "high", "medium", "low", "unknown"} {
		if !seen[s] {
			t.Errorf("ValidSeverities is missing %q", s)
		}
	}
	if len(ValidSeverities) != 5 {
		t.Errorf("expected 5 valid severities, got %d", len(ValidSeverities))
	}
}

func TestNormalizeSeverity_ProducesOnlyValidBands(t *testing.T) {
	valid := make(map[string]bool)
	for _, s := range ValidSeverities {
		valid[s] = true
	}
	inputs := []string{"ERROR", "WARNING", "INFO", "CRITICAL", "", "bogus", "HIGH", "MEDIUM", "LOW"}
	for _, in := range inputs {
		got := NormalizeSeverity(in)
		if !valid[got] {
			t.Errorf("NormalizeSeverity(%q) = %q, not in ValidSeverities", in, got)
		}
	}
}

func TestNormalizeCVSSSeverity_ProducesOnlyValidBands(t *testing.T) {
	valid := make(map[string]bool)
	for _, s := range ValidSeverities {
		valid[s] = true
	}
	scores := []string{"9.8", "7.5", "5.3", "2.1", "", "n/a", "0", "10.0", "-1"}
	for _, s := range scores {
		got := NormalizeCVSSSeverity(s)
		if !valid[got] {
			t.Errorf("NormalizeCVSSSeverity(%q) = %q, not in ValidSeverities", s, got)
		}
	}
}
