package main

import (
	"testing"
	"time"
)

func TestArXivIdentifierFunctions(t *testing.T) {
	type testCase struct {
		name       string
		text       string
		wantID     string
		shouldFail bool
	}

	newFormatTests := []testCase{
		{"Valid new format", "https://arxiv.org/abs/2510.11713v1", "2510.11713v1", false},
		{"New format no version", "https://arxiv.org/abs/1905.00001", "1905.00001", false},
		{"Invalid new format - short number", "https://arxiv.org/abs/2510.1171", "", true},
		{"Non-arXiv URL", "https://example.com/abs/2510.11713v1", "", true},
		{"Old format input", "https://arxiv.org/abs/hep-th/9901001", "", true},
	}

	oldFormatTests := []testCase{
		{"Valid old format", "https://arxiv.org/abs/hep-th/9901001", "hep-th/9901001", false},
		{"Old format with version", "https://arxiv.org/abs/cs.CL/0307012v2", "cs.CL/0307012v2", false},
		{"Old format with uncommon archive", "https://arxiv.org/abs/q-bio/0411001v3", "q-bio/0411001v3", false},
		{"Modern format input", "https://arxiv.org/abs/2510.11713v1", "", true},
		{"Invalid old format - missing slash", "https://arxiv.org/abs/csCL0307012v2", "", true},
	}

	combinedTests := []testCase{
		// New
		{"Combined - new", "https://arxiv.org/abs/2510.11713v1", "2510.11713v1", false},
		{"Combined - new no version", "https://arxiv.org/abs/1905.00001", "1905.00001", false},
		// Old
		{"Combined - old", "https://arxiv.org/abs/hep-th/9901001", "hep-th/9901001", false},
		{"Combined - old with version", "https://arxiv.org/abs/cs.CL/0307012v2", "cs.CL/0307012v2", false},
		// Invalid
		{"Combined - invalid domain", "https://example.com/abs/hep-th/9901001", "", true},
		{"Combined - missing ID", "https://arxiv.org/abs/", "", true},
		{"Combined - gibberish", "arxiv.org/abs/???", "", true},
	}

	// Run tests
	runTests := func(fn func(string) (string, error), name string, cases []testCase) {
		for _, tc := range cases {
			t.Run(name+"_"+tc.name, func(t *testing.T) {
				got, err := fn(tc.text)
				if tc.shouldFail {
					if err == nil {
						t.Errorf("Expected error, got none (output: %q)", got)
					}
				} else {
					if err != nil {
						t.Errorf("Unexpected error: %v", err)
					} else if got != tc.wantID {
						t.Errorf("Expected %q, got %q", tc.wantID, got)
					}
				}
			})
		}
	}

	runTests(arXivIdentifer_NewerIdFormat, "NewFormat", newFormatTests)
	runTests(arXivIdentifer_OlderIdFormat, "OldFormat", oldFormatTests)
	runTests(arXivIdentifer, "Combined", combinedTests)
}

func TestSplitArxivIDVersion(t *testing.T) {
	type testCase struct {
		input       string
		expectedID  string
		expectedVer string
		description string
	}

	testCases := []testCase{
		// Valid newer arXiv IDs
		{"2510.11713v1", "2510.11713", "v1", "Newer arXiv ID with version"},
		{"1905.00001", "1905.00001", "", "Newer arXiv ID without version"},
		{"1234.56789v99", "1234.56789", "v99", "Newer arXiv ID with high version"},

		// Valid older arXiv IDs
		{"hep-th/9901001v3", "hep-th/9901001", "v3", "Older arXiv ID with version"},
		{"cs.CL/0307012", "cs.CL/0307012", "", "Older arXiv ID without version"},
		{"math.AG/0000001v22", "math.AG/0000001", "v22", "Older arXiv ID with high version"},

		// Invalid or tricky cases
		{"hep-th/9901001vx", "hep-th/9901001vx", "", "Invalid version suffix (non-digit)"},
		{"v1", "v1", "", "Just version, not an ID"},
		{"", "", "", "Empty input"},
		{"v123", "v123", "", "Looks like version only, should not split"},
		{"cs/1234567v", "cs/1234567v", "", "Ends with v but no digits"},
		{"math/0000001v1extra", "math/0000001v1extra", "", "Extra characters after version"},
	}

	implementations := []struct {
		name string
		fn   func(string) (string, string)
	}{
		{"Regex", SplitArxivIDVersion_2},
		{"Manual", SplitArxivIDVersion},
	}

	for _, impl := range implementations {
		for _, tc := range testCases {
			t.Run(impl.name+"_"+tc.description, func(t *testing.T) {
				gotID, gotVer := impl.fn(tc.input)
				if gotID != tc.expectedID || gotVer != tc.expectedVer {
					t.Errorf("[%s] Input: %q → got ID: %q, version: %q; want ID: %q, version: %q",
						impl.name, tc.input, gotID, gotVer, tc.expectedID, tc.expectedVer)
				}
			})
		}
	}
}

func TestParseArxivLine(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      *ArxivInfo
		wantError bool
	}{
		{
			name:  "Standard ID with version",
			input: "arXiv:2005.14165v4  [cs.CL]  22 Jul 2020",
			want: &ArxivInfo{
				ID:        "2005.14165",
				Version:   "v4",
				Category:  "cs.CL",
				Published: time.Date(2020, 7, 22, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name:  "No version",
			input: "arXiv:2101.00001 [math.GT] 1 Jan 2021",
			want: &ArxivInfo{
				ID:        "2101.00001",
				Version:   "",
				Category:  "math.GT",
				Published: time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name:  "Extra spaces",
			input: "  arXiv:2303.12345v2   [physics.optics]   15 Mar 2023  ",
			want: &ArxivInfo{
				ID:        "2303.12345",
				Version:   "v2",
				Category:  "physics.optics",
				Published: time.Date(2023, 3, 15, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name:      "Missing category brackets",
			input:     "arXiv:2303.12345v2 physics.optics 15 Mar 2023",
			wantError: true,
		},
		{
			name:      "Invalid date",
			input:     "arXiv:2303.12345v2 [physics.optics] 99 Foo 2023",
			wantError: true,
		},
		{
			name:      "Completely invalid format",
			input:     "something totally different",
			wantError: true,
		},
		{
			name:  "No arXiv prefix",
			input: "2306.54321v1 [stat.ML] 10 Oct 2022",
			want: &ArxivInfo{
				ID:        "2306.54321",
				Version:   "v1",
				Category:  "stat.ML",
				Published: time.Date(2022, 10, 10, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name:      "Missing date",
			input:     "arXiv:2001.00001v1 [cs.AI]",
			wantError: true,
		},
		{
			name:      "Empty input",
			input:     "",
			wantError: true,
		},
		{
			name:      "Only ID",
			input:     "arXiv:2001.00001v1",
			wantError: true,
		},
		{
			name:  "Standard ID with version with Square brackets",
			input: "[arXiv:2005.14165v4  [cs.CL]  22 Jul 2020]  ",
			want: &ArxivInfo{
				ID:        "2005.14165",
				Version:   "v4",
				Category:  "cs.CL",
				Published: time.Date(2020, 7, 22, 0, 0, 0, 0, time.UTC),
			},
		},

		// TODO: add support for older IDs like "hep-th/9901001v2" if needed
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseArxivLine(tt.input)
			if (err != nil) != tt.wantError {
				t.Fatalf("expected error = %v, got %v", tt.wantError, err)
			}
			if err == nil && !equalArxivInfo(got, tt.want) {
				t.Errorf("expected %+v, got %+v", tt.want, got)
			}
		})
	}
}

func equalArxivInfo(a, b *ArxivInfo) bool {
	// Custom comparison to avoid false fails due to time zones
	return a.ID == b.ID &&
		a.Version == b.Version &&
		a.Category == b.Category &&
		a.Published.Equal(b.Published)
}
