package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JakeTRogers/timeBuddy/v2/logger"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// Test fixtures and helpers
var (
	// Test time for consistent testing
	testTime = time.Date(2024, 6, 15, 14, 30, 0, 0, time.UTC)
)

// assertError checks if error state matches expectation
func assertError(t *testing.T, err error, expectError bool, errorContains string) {
	t.Helper()
	if expectError {
		if err == nil {
			t.Fatal("expected error but got none")
		}
		if errorContains != "" && !strings.Contains(err.Error(), errorContains) {
			t.Fatalf("expected error to contain %q, got: %v", errorContains, err)
		}
	} else if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// assertEqual checks if two comparable values are equal
func assertEqual[T comparable](t *testing.T, got, want T, format string, args ...any) {
	t.Helper()
	if got == want {
		return
	}
	if format != "" {
		t.Errorf(format, args...)
		return
	}
	t.Errorf("expected %v, got %v", want, got)
}

func toStrings(values []any) []string {
	result := make([]string, len(values))
	for i, v := range values {
		result[i] = fmt.Sprint(v)
	}
	return result
}

// makeTimezoneDetail creates a test timezone detail
func makeTimezoneDetail(name string) timezoneDetail {
	return timezoneDetail{
		name:        name,
		currentTime: testTime,
		hours: []time.Time{
			time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC),
			time.Date(2024, 6, 15, 1, 0, 0, 0, time.UTC),
			time.Date(2024, 6, 15, 2, 0, 0, 0, time.UTC),
			time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC),
			time.Date(2024, 6, 15, 13, 0, 0, 0, time.UTC),
			time.Date(2024, 6, 15, 23, 0, 0, 0, time.UTC),
		},
	}
}

func Test_NewRootCmd(t *testing.T) {
	t.Parallel()
	cmd := NewRootCmd()
	if cmd == nil {
		t.Fatal("NewRootCmd() should not return nil")
	}
	if cmd.Use != "timeBuddy" {
		t.Errorf("Expected Use to be 'timeBuddy', got %s", cmd.Use)
	}
}

func Test_NewRootCmd_independentInstances(t *testing.T) {
	t.Parallel()
	cmd1 := NewRootCmd()
	cmd2 := NewRootCmd()
	if cmd1 == cmd2 {
		t.Error("NewRootCmd() should return independent instances")
	}
}

func Test_parseOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		input          string
		expectedHour   int
		expectedOffset int
		expectError    bool
	}{
		{
			name:           "hour with positive offset",
			input:          "15+11",
			expectedHour:   15,
			expectedOffset: 660,
			expectError:    false,
		},
		{
			name:           "hour with negative offset",
			input:          "9-4",
			expectedHour:   9,
			expectedOffset: -240,
			expectError:    false,
		},
		{
			name:           "hour only (UTC)",
			input:          "12",
			expectedHour:   12,
			expectedOffset: 0,
			expectError:    false,
		},
		{
			name:           "zero hour with offset",
			input:          "0+5",
			expectedHour:   0,
			expectedOffset: 300,
			expectError:    false,
		},
		{
			name:           "hour 23 with negative offset",
			input:          "23-8",
			expectedHour:   23,
			expectedOffset: -480,
			expectError:    false,
		},
		{
			name:           "hour with fractional offset",
			input:          "10+5.5",
			expectedHour:   10,
			expectedOffset: 330,
			expectError:    false,
		},
		{
			name:           "hour with hh:mm offset",
			input:          "8-05:45",
			expectedHour:   8,
			expectedOffset: -345,
			expectError:    false,
		},
		{
			name:           "invalid format with multiple plus signs",
			input:          "15+5+3",
			expectedHour:   0,
			expectedOffset: 0,
			expectError:    true,
		},
		{
			name:           "invalid format with multiple minus signs",
			input:          "15-5-3",
			expectedHour:   0,
			expectedOffset: 0,
			expectError:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			hour, offset, err := parseOffset(tt.input)

			assertError(t, err, tt.expectError, "")
			if tt.expectError {
				return
			}

			assertEqual(t, hour, tt.expectedHour, "Expected hour %d, got %d", tt.expectedHour, hour)
			assertEqual(t, offset, tt.expectedOffset, "Expected offset %d, got %d", tt.expectedOffset, offset)
		})
	}
}

// loadTimezones returns the real timezone details for names on date, in order.
func loadTimezones(t *testing.T, date string, names ...string) timezoneDetails {
	t.Helper()
	zones := make(timezoneDetails, 0, len(names))
	for _, name := range names {
		zones = append(zones, loadTimezone(t, name, date))
	}
	return zones
}

func Test_parseHighlightFlag(t *testing.T) {
	t.Parallel()
	// On 2024-01-15 these timezones are at -5, 0, +9 and +11 all day.
	steadyZones := []string{"America/New_York", "Europe/London", "Asia/Tokyo", "Australia/Sydney"}

	tests := []struct {
		name          string
		highlight     string
		date          string
		timezones     []string
		expectError   bool
		errorContains string
		expectedIndex int
	}{
		{
			name:          "empty highlight",
			highlight:     "",
			expectedIndex: -1,
		},
		{
			name:          "valid hour with positive offset",
			highlight:     "15+11",
			expectedIndex: 4,
		},
		{
			name:          "valid hour with negative offset",
			highlight:     "9-5",
			expectedIndex: 14,
		},
		{
			name:          "valid hour UTC",
			highlight:     "12",
			expectedIndex: 12,
		},
		{
			name:          "fractional offset rounds to nearest column",
			highlight:     "9+5.5",
			timezones:     []string{"Asia/Kolkata"},
			expectedIndex: 4,
		},
		{
			name:          "hour out of range (negative)",
			highlight:     "-1+5",
			expectError:   true,
			errorContains: "hour must be between 0 and 23",
		},
		{
			name:          "hour out of range (too large)",
			highlight:     "24+0",
			expectError:   true,
			errorContains: "hour must be between 0 and 23",
		},
		{
			name:          "offset not in configured timezones",
			highlight:     "15+6",
			expectError:   true,
			errorContains: "no displayed timezone",
		},
		{
			name:          "offset after fall back is accepted",
			highlight:     "9-5",
			date:          "2026-11-01",
			timezones:     []string{"America/New_York"},
			expectedIndex: 14,
		},
		{
			name:          "offset before fall back is rejected after it",
			highlight:     "9-4",
			date:          "2026-11-01",
			timezones:     []string{"America/New_York"},
			expectError:   true,
			errorContains: "no displayed timezone with UTC offset of -240 minutes",
		},
		{
			name:          "first of repeated hour",
			highlight:     "1-4",
			date:          "2026-11-01",
			timezones:     []string{"America/New_York"},
			expectedIndex: 5,
		},
		{
			name:          "second of repeated hour",
			highlight:     "1-5",
			date:          "2026-11-01",
			timezones:     []string{"America/New_York"},
			expectedIndex: 6,
		},
		{
			name:          "offset changed before display date began is accepted",
			highlight:     "12+11",
			date:          "2026-10-04",
			timezones:     []string{"Australia/Sydney"},
			expectedIndex: 1,
		},
		{
			name:          "offset from before display date began is rejected",
			highlight:     "12+10",
			date:          "2026-10-04",
			timezones:     []string{"Australia/Sydney"},
			expectError:   true,
			errorContains: "no displayed timezone with UTC offset of +600 minutes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			date := tt.date
			if date == "" {
				date = "2024-01-15"
			}
			timezones := tt.timezones
			if timezones == nil {
				timezones = steadyZones
			}
			index, err := parseHighlightFlag(tt.highlight, loadTimezones(t, date, timezones...))

			assertError(t, err, tt.expectError, tt.errorContains)
			if tt.expectError {
				return
			}
			assertEqual(t, index, tt.expectedIndex, "Expected index %d, got %d", tt.expectedIndex, index)
		})
	}
}

func Test_hasTimezoneWithOffset(t *testing.T) {
	t.Parallel()
	// America/New_York falls back from -4 to -5 at 06:00 UTC on 2026-11-01.
	zones := loadTimezones(t, "2026-11-01", "America/New_York", "Asia/Tokyo")

	tests := []struct {
		name     string
		column   int
		offset   int
		expected bool
	}{
		{"offset in column before change", 5, -240, true},
		{"offset in column after change", 6, -300, true},
		{"offset before change not in column after it", 6, -240, false},
		{"offset after change not in column before it", 5, -300, false},
		{"offset of other timezone", 0, 540, true},
		{"offset of no timezone", 12, 300, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := hasTimezoneWithOffset(zones, tt.column, tt.offset)
			assertEqual(t, result, tt.expected, "Expected %v, got %v", tt.expected, result)
		})
	}
}

func Test_deduplicateSlice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    []string
		expected []string
	}{
		{
			name:     "no duplicates",
			input:    []string{"a", "b", "c"},
			expected: []string{"a", "b", "c"},
		},
		{
			name:     "with duplicates",
			input:    []string{"a", "b", "a", "c", "b"},
			expected: []string{"a", "b", "c"},
		},
		{
			name:     "all duplicates",
			input:    []string{"a", "a", "a"},
			expected: []string{"a"},
		},
		{
			name:     "empty slice",
			input:    []string{},
			expected: []string{},
		},
		{
			name:     "single element",
			input:    []string{"a"},
			expected: []string{"a"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := deduplicateSlice(tt.input)
			if !slices.Equal(result, tt.expected) {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func Test_formatOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		offset   int
		expected string
	}{
		{"positive whole hour offset", 300, "+5"},
		{"negative whole hour offset", -480, "-8"},
		{"zero offset", 0, "+0"},
		{"positive half hour offset", 330, "+5:30"},
		{"negative half hour offset", -570, "-9:30"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := formatOffset(tt.offset)
			assertEqual(t, result, tt.expected, "Expected %s, got %s", tt.expected, result)
		})
	}
}

func Test_validateLiveDateExclusion(t *testing.T) {
	t.Parallel()
	cmd := &cobra.Command{}
	cmd.Flags().Bool("live", false, "")
	cmd.Flags().String("date", time.Now().Format(time.DateOnly), "")

	// No flags set
	if err := validateLiveDateExclusion(cmd); err != nil {
		t.Fatalf("expected no error when flags unset, got %v", err)
	}

	// Only live set
	if err := cmd.Flags().Set("live", "true"); err != nil {
		t.Fatalf("failed to set live flag: %v", err)
	}
	if err := validateLiveDateExclusion(cmd); err != nil {
		t.Fatalf("expected no error when only live set, got %v", err)
	}

	// Both live and date set
	if err := cmd.Flags().Set("date", "2025-12-22"); err != nil {
		t.Fatalf("failed to set date flag: %v", err)
	}
	if err := validateLiveDateExclusion(cmd); err == nil {
		t.Fatalf("expected error when both live and date are set")
	}
}

// loadTimezone returns the real timezone detail for name on date, failing the test on error.
func loadTimezone(t *testing.T, name, date string) timezoneDetail {
	t.Helper()
	zone, err := getZoneInfo(name, date, logger.GetLogger())
	if err != nil {
		t.Fatalf("getZoneInfo(%q, %q): %v", name, date, err)
	}
	return zone
}

func Test_formatRowLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		timezone string
		date     string
		want     string
	}{
		{
			name:     "single offset",
			timezone: "Asia/Tokyo",
			date:     "2026-11-01",
			want:     "Asia/Tokyo [JST,+9]",
		},
		{
			name:     "half hour offset",
			timezone: "Asia/Kolkata",
			date:     "2024-06-15",
			want:     "Asia/Kolkata [IST,+5:30]",
		},
		{
			name:     "offset changes during display date",
			timezone: "America/New_York",
			date:     "2026-11-01",
			want:     "America/New_York [EDT,-4 → EST,-5]",
		},
		{
			name:     "offset changed before display date began",
			timezone: "Australia/Sydney",
			date:     "2026-10-04",
			want:     "Australia/Sydney [AEDT,+11]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			zone := loadTimezone(t, tt.timezone, tt.date)
			got := formatRowLabel(zone, tt.date)
			assertEqual(t, got, tt.want, "expected label %q, got %q", tt.want, got)
		})
	}
}

func Test_formatRowLabel_today(t *testing.T) {
	t.Parallel()
	today := time.Now().Format(time.DateOnly)
	zone := loadTimezone(t, "Asia/Tokyo", today)
	want := "Asia/Tokyo [JST,+9]\n" + zone.currentTime.Format("Monday, Jan 2 3:04PM")
	got := formatRowLabel(zone, today)
	assertEqual(t, got, want, "expected label %q, got %q", want, got)
}

func Test_formatHours(t *testing.T) {
	t.Parallel()
	zone := makeTimezoneDetail("America/New_York")

	tests := []struct {
		name              string
		twelveHourEnabled bool
		expected          func(timezoneDetail) []string
	}{
		{
			name:              "24-hour format",
			twelveHourEnabled: false,
			expected: func(zone timezoneDetail) []string {
				return []string{zone.currentTime.Format("Mon"), " 1", " 2", "12", "13", "23"}
			},
		},
		{
			name:              "12-hour format",
			twelveHourEnabled: true,
			expected: func(zone timezoneDetail) []string {
				return []string{zone.currentTime.Format("Mon"), " 1\nam", " 2\nam", "12\npm", " 1\npm", "11\npm"}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := formatHours(zone, tt.twelveHourEnabled)
			expected := tt.expected(zone)
			if !slices.Equal(toStrings(result), expected) {
				t.Errorf("Expected %v, got %v", expected, toStrings(result))
			}
		})
	}
}

func Test_getZoneInfo(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()

	tests := []struct {
		name     string
		timezone string
		date     string
		validate func(t *testing.T, zone timezoneDetail)
	}{
		{
			name:     "valid timezone UTC",
			timezone: "UTC",
			date:     time.Now().Format(time.DateOnly),
			validate: func(t *testing.T, zone timezoneDetail) {
				if zone.name != "UTC" {
					t.Errorf("Expected name 'UTC', got '%s'", zone.name)
				}
				if len(zone.hours) != 24 {
					t.Errorf("Expected 24 hours, got %d", len(zone.hours))
				}
			},
		},
		{
			name:     "valid timezone America/New_York",
			timezone: "America/New_York",
			date:     "2024-06-15",
			validate: func(t *testing.T, zone timezoneDetail) {
				if zone.name != "America/New_York" {
					t.Errorf("Expected name 'America/New_York', got '%s'", zone.name)
				}
				if len(zone.hours) != 24 {
					t.Errorf("Expected 24 hours, got %d", len(zone.hours))
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			zone, err := getZoneInfo(tt.timezone, tt.date, log)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.validate(t, zone)
		})
	}
}

func Test_getZoneInfo_errors(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()

	tests := []struct {
		name          string
		timezone      string
		date          string
		errorContains string
	}{
		{
			name:          "invalid timezone",
			timezone:      "Invalid/Timezone",
			date:          time.Now().Format(time.DateOnly),
			errorContains: "invalid timezone",
		},
		{
			name:          "invalid date format",
			timezone:      "UTC",
			date:          "not-a-date",
			errorContains: "invalid date",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := getZoneInfo(tt.timezone, tt.date, log)
			if err == nil {
				t.Fatal("expected error but got none")
			}
			if !strings.Contains(err.Error(), tt.errorContains) {
				t.Errorf("expected error to contain %q, got: %v", tt.errorContains, err)
			}
		})
	}
}

func Test_getHours(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()

	loc, err := time.LoadLocation("UTC")
	if err != nil {
		t.Fatalf("Failed to load UTC location: %v", err)
	}

	hours, err := getHours("2024-06-15", loc, log)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(hours) != 24 {
		t.Errorf("Expected 24 hours, got %d", len(hours))
	}

	// Verify hours are sequential
	for i := range len(hours) - 1 {
		diff := hours[i+1].Sub(hours[i])
		if diff != time.Hour {
			t.Errorf("Expected 1 hour difference between hours[%d] and hours[%d], got %v", i, i+1, diff)
		}
	}
}

func Test_getHours_invalidDate(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()

	loc, err := time.LoadLocation("UTC")
	if err != nil {
		t.Fatalf("Failed to load UTC location: %v", err)
	}

	_, err = getHours("invalid-date", loc, log)
	if err == nil {
		t.Fatal("expected error for invalid date but got none")
	}
	if !strings.Contains(err.Error(), "failed to parse date") {
		t.Errorf("expected error to contain 'failed to parse date', got: %v", err)
	}
}

// Test_initializeConfig checks what each state of the config file logs at the default verbosity,
// where the user sees errors only, and which commands it stops.
func Test_initializeConfig(t *testing.T) {
	const invalid = "color: [\n"
	tests := []struct {
		name    string
		command []string // empty means the root command
		content string   // empty means there is no config file
		wantLog string   // empty means nothing is logged
		wantErr string   // empty means no error
	}{
		{name: "no file on the first run"},
		{name: "valid file", content: "color: true\n"},
		{name: "invalid file stops the root command", content: invalid, wantErr: "fix or delete"},
		{name: "invalid file stops the wizard", command: []string{"wizard"}, content: invalid, wantErr: "fix or delete"},
		{name: "invalid file does not stop list", command: []string{"list"}, content: invalid, wantLog: "failed to read config file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configFile := filepath.Join(setupTestHome(t), ".timeBuddy.yaml")
			if tt.content != "" {
				if err := os.WriteFile(configFile, []byte(tt.content), 0o600); err != nil {
					t.Fatalf("failed to write config file: %v", err)
				}
			}
			cmd, _, err := NewRootCmd().Find(tt.command)
			if err != nil {
				t.Fatalf("failed to find command %q: %v", tt.command, err)
			}

			var logged bytes.Buffer
			log := zerolog.New(&logged)
			err = initializeConfig(cmd, viper.New(), &log)
			assertError(t, err, tt.wantErr != "", tt.wantErr)

			if tt.wantLog == "" && logged.Len() > 0 {
				t.Errorf("initializeConfig() logged %q, want nothing", logged.String())
			}
			if !strings.Contains(logged.String(), tt.wantLog) {
				t.Errorf("initializeConfig() logged %q, want %q", logged.String(), tt.wantLog)
			}
		})
	}
}

// Test_NewRootCmd_invalidConfigFile checks that a run never replaces a config file it cannot read,
// which would lose the saved timezones over a typo.
func Test_NewRootCmd_invalidConfigFile(t *testing.T) {
	const content = "timezone:\n  - Asia/Tokyo\ncolor: [\n"
	configFile := filepath.Join(setupTestHome(t), ".timeBuddy.yaml")
	if err := os.WriteFile(configFile, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}

	var stderr bytes.Buffer
	cmd := NewRootCmd()
	cmd.SetArgs([]string{"--timezone", "UTC"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(&stderr)
	assertError(t, cmd.Execute(), true, configFile)

	got, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatalf("failed to read config file: %v", err)
	}
	assertEqual(t, string(got), content, "")
	if strings.Contains(stderr.String(), "Usage:") {
		t.Errorf("the usage text buries the error:\n%s", stderr.String())
	}
}

// Test_processTimezones tests the processTimezones function
func Test_processTimezones(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	timezones := []string{"UTC", "America/New_York"}
	date := testTime.Format(time.DateOnly)

	zones, err := processTimezones(timezones, localZone{}, date, log)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(zones) != 2 {
		t.Errorf("Expected 2 zones, got %d", len(zones))
	}

	if zones[0].name != "UTC" {
		t.Errorf("Expected first zone to be UTC, got %s", zones[0].name)
	}

	if zones[1].name != "America/New_York" {
		t.Errorf("Expected second zone to be America/New_York, got %s", zones[1].name)
	}
}

func Test_processTimezones_invalidTimezone(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	timezones := []string{"Invalid/Timezone"}
	date := testTime.Format(time.DateOnly)

	_, err := processTimezones(timezones, localZone{}, date, log)
	if err == nil {
		t.Fatal("expected error for invalid timezone but got none")
	}
	if !strings.Contains(err.Error(), "invalid timezone") {
		t.Errorf("expected error to contain 'invalid timezone', got: %v", err)
	}
}

// Test_processHighlightFlag tests the processHighlightFlag function
func Test_processHighlightFlag_func(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	zones := loadTimezones(t, "2024-01-15", "America/New_York", "Europe/London")

	tests := []struct {
		name          string
		highlightVal  string
		flagChanged   bool
		expectedHour  int
		expectError   bool
		errorContains string
	}{
		{
			name:         "flag not changed",
			highlightVal: "",
			flagChanged:  false,
			expectedHour: -1,
			expectError:  false,
		},
		{
			name:         "valid highlight with offset",
			highlightVal: "15+0",
			flagChanged:  true,
			expectedHour: 15,
			expectError:  false,
		},
		{
			name:          "invalid highlight format",
			highlightVal:  "oops",
			flagChanged:   true,
			expectError:   true,
			errorContains: "invalid format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Create a mock command for testing
			cmd := &cobra.Command{}
			cmd.Flags().String("highlight", "", "test flag")
			if tt.flagChanged {
				if err := cmd.Flags().Set("highlight", tt.highlightVal); err != nil {
					t.Fatalf("failed to set highlight flag: %v", err)
				}
			}

			hour, err := processHighlightFlag(cmd, zones, tt.highlightVal, log)

			assertError(t, err, tt.expectError, tt.errorContains)
			if tt.expectError {
				return
			}

			assertEqual(t, hour, tt.expectedHour, "Expected hour %d, got %d", tt.expectedHour, hour)
		})
	}
}

// Test_bindFlags tests the bindFlags function
func Test_bindFlags(t *testing.T) {
	log := logger.GetLogger()

	setupTestHome(t)

	// Create a test command with flags
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().Bool("color", false, "color flag")
	cmd.Flags().String("timezone", "", "timezone flag")

	// Create a viper instance and set some values
	testViper := viper.New()
	testViper.Set("color", true)
	testViper.Set("timezone", "America/New_York")

	// Bind the flags
	bindFlags(cmd, testViper, log)

	// Check that the color flag was set
	colorFlag := cmd.Flags().Lookup("color")
	if colorFlag == nil {
		t.Fatal("color flag not found")
	}

	colorVal, err := cmd.Flags().GetBool("color")
	if err != nil {
		t.Errorf("Failed to get color flag: %v", err)
	}
	if colorVal != true {
		t.Errorf("Expected color flag to be true, got %v", colorVal)
	}
}

// Test_getHours_halfHourOffset tests getHours with timezones that have 30-minute offsets
func Test_getHours_halfHourOffset(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()

	// Asia/Kolkata (India) has a +5:30 offset
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Skipf("Failed to load Asia/Kolkata location: %v", err)
	}

	hours, err := getHours("2024-06-15", loc, log)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(hours) != 24 {
		t.Errorf("Expected 24 hours, got %d", len(hours))
	}

	// Verify all hours are in the correct location
	for i, h := range hours {
		loc := h.Location()
		if loc.String() != "Asia/Kolkata" {
			t.Errorf("Hour %d has wrong location: expected Asia/Kolkata, got %s", i, loc.String())
		}
	}
}

// Test_formatHours_edgeCases tests formatHours with various edge cases
func Test_formatHours_edgeCases(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		hours             []int
		twelveHourEnabled bool
		expected          func(timezoneDetail) []string
	}{
		{
			name:              "midnight in 12-hour format",
			hours:             []int{0, 1, 2},
			twelveHourEnabled: true,
			expected: func(zone timezoneDetail) []string {
				return []string{zone.currentTime.Format("Mon"), " 1\nam", " 2\nam"}
			},
		},
		{
			name:              "noon in 12-hour format",
			hours:             []int{0, 11, 12, 13},
			twelveHourEnabled: true,
			expected: func(timezoneDetail) []string {
				return []string{"Sat", "11\nam", "12\npm", " 1\npm"}
			},
		},
		{
			name:              "23:00 in 12-hour format",
			hours:             []int{0, 22, 23},
			twelveHourEnabled: true,
			expected: func(timezoneDetail) []string {
				return []string{"Sat", "10\npm", "11\npm"}
			},
		},
		{
			name:              "24-hour format",
			hours:             []int{0, 12, 23},
			twelveHourEnabled: false,
			expected: func(zone timezoneDetail) []string {
				return []string{zone.currentTime.Format("Mon"), "12", "23"}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var hourTimes []time.Time
			for _, h := range tt.hours {
				hourTimes = append(hourTimes, time.Date(2024, 6, 15, h, 0, 0, 0, time.UTC))
			}

			zone := timezoneDetail{
				name:        "Test/Zone",
				currentTime: time.Date(2024, 6, 15, 0, 0, 0, 0, time.UTC),
				hours:       hourTimes,
			}

			result := formatHours(zone, tt.twelveHourEnabled)
			expected := tt.expected(zone)
			if !slices.Equal(toStrings(result), expected) {
				t.Errorf("Expected %v, got %v", expected, toStrings(result))
			}
		})
	}
}

// Test_deduplicateSlice_order tests that deduplicateSlice maintains correct order
func Test_deduplicateSlice_order(t *testing.T) {
	t.Parallel()
	input := []string{"first", "second", "first", "third", "second", "fourth"}
	expected := []string{"first", "second", "third", "fourth"}

	result := deduplicateSlice(input)

	if !slices.Equal(result, expected) {
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Test_parseColonOffset tests the parseColonOffset helper function
func Test_parseColonOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		input           string
		expectedMinutes int
		expectError     bool
		errorContains   string
	}{
		{
			name:            "valid positive offset 05:30",
			input:           "05:30",
			expectedMinutes: 330,
			expectError:     false,
		},
		{
			name:            "valid positive offset 05:45",
			input:           "05:45",
			expectedMinutes: 345,
			expectError:     false,
		},
		{
			name:            "valid whole hour 08:00",
			input:           "08:00",
			expectedMinutes: 480,
			expectError:     false,
		},
		{
			name:            "invalid format no colon",
			input:           "0530",
			expectedMinutes: 0,
			expectError:     true,
			errorContains:   "invalid offset",
		},
		{
			name:            "invalid hours",
			input:           "xx:30",
			expectedMinutes: 0,
			expectError:     true,
			errorContains:   "invalid offset hours",
		},
		{
			name:            "invalid minutes",
			input:           "05:xx",
			expectedMinutes: 0,
			expectError:     true,
			errorContains:   "invalid offset minutes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := parseColonOffset(tt.input)

			assertError(t, err, tt.expectError, tt.errorContains)
			if tt.expectError {
				return
			}

			assertEqual(t, result, tt.expectedMinutes, "Expected %d minutes, got %d", tt.expectedMinutes, result)
		})
	}
}

// Test_parseDecimalOffset tests the parseDecimalOffset helper function
func Test_parseDecimalOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		input           string
		expectedMinutes int
		expectError     bool
		errorContains   string
	}{
		{
			name:            "valid half hour offset 5.5",
			input:           "5.5",
			expectedMinutes: 330,
			expectError:     false,
		},
		{
			name:            "valid quarter hour offset 5.25",
			input:           "5.25",
			expectedMinutes: 315,
			expectError:     false,
		},
		{
			name:            "valid three-quarter offset 5.75",
			input:           "5.75",
			expectedMinutes: 345,
			expectError:     false,
		},
		{
			name:            "negative decimal offset -5.5",
			input:           "-5.5",
			expectedMinutes: -330,
			expectError:     false,
		},
		{
			name:            "whole number offset 8.0",
			input:           "8.0",
			expectedMinutes: 480,
			expectError:     false,
		},
		{
			name:            "invalid decimal offset",
			input:           "not_a_number",
			expectedMinutes: 0,
			expectError:     true,
			errorContains:   "invalid offset",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := parseDecimalOffset(tt.input)

			assertError(t, err, tt.expectError, tt.errorContains)
			if tt.expectError {
				return
			}

			assertEqual(t, result, tt.expectedMinutes, "Expected %d minutes, got %d", tt.expectedMinutes, result)
		})
	}
}

// Test_parseHHMMOffset tests the parseHHMMOffset helper function
func Test_parseHHMMOffset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		input           string
		expectedMinutes int
		expectError     bool
		errorContains   string
	}{
		{
			name:            "valid four digit offset 0530",
			input:           "0530",
			expectedMinutes: 330,
			expectError:     false,
		},
		{
			name:            "valid four digit offset 0545",
			input:           "0545",
			expectedMinutes: 345,
			expectError:     false,
		},
		{
			name:            "valid whole hour 0800",
			input:           "0800",
			expectedMinutes: 480,
			expectError:     false,
		},
		{
			name:            "invalid characters xxxx",
			input:           "xxxx",
			expectedMinutes: 0,
			expectError:     true,
			errorContains:   "invalid offset hours",
		},
		{
			name:            "invalid minutes 05xx",
			input:           "05xx",
			expectedMinutes: 0,
			expectError:     true,
			errorContains:   "invalid offset minutes",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := parseHHMMOffset(tt.input)

			assertError(t, err, tt.expectError, tt.errorContains)
			if tt.expectError {
				return
			}

			assertEqual(t, result, tt.expectedMinutes, "Expected %d minutes, got %d", tt.expectedMinutes, result)
		})
	}
}

// Test_displayedTimezones checks that the local timezone is added first only
// when neither the Local alias nor its resolved name is selected, and is shown
// once when both are, without changing the selected timezones.
func Test_displayedTimezones(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	const (
		tokyo = "Asia/Tokyo"
		utc   = "Etc/UTC"
	)

	tests := []struct {
		name         string
		selected     []string
		localName    string
		excludeLocal bool
		want         []string
	}{
		{
			name:      "adds local to empty list",
			selected:  []string{},
			localName: utc,
			want:      []string{"Local"},
		},
		{
			name:      "prepends local to unselected list",
			selected:  []string{tokyo},
			localName: utc,
			want:      []string{"Local", tokyo},
		},
		{
			name:      "resolved name selected keeps its position",
			selected:  []string{tokyo, utc},
			localName: utc,
			want:      []string{tokyo, utc},
		},
		{
			name:      "alias before resolved name shows alias once",
			selected:  []string{"Local", tokyo, utc},
			localName: utc,
			want:      []string{"Local", tokyo},
		},
		{
			name:      "resolved name before alias shows resolved name once",
			selected:  []string{tokyo, utc, "Local"},
			localName: utc,
			want:      []string{tokyo, utc},
		},
		{
			name:      "unresolved adds local",
			selected:  []string{tokyo},
			localName: "",
			want:      []string{"Local", tokyo},
		},
		{
			name:      "unresolved selected alias keeps its position",
			selected:  []string{tokyo, "Local"},
			localName: "",
			want:      []string{tokyo, "Local"},
		},
		{
			name:      "unresolved does not match a selected name",
			selected:  []string{utc},
			localName: "",
			want:      []string{"Local", utc},
		},
		{
			name:         "exclude-local does not add unselected local",
			selected:     []string{tokyo},
			localName:    utc,
			excludeLocal: true,
			want:         []string{tokyo},
		},
		{
			name:         "exclude-local still shows selected local once",
			selected:     []string{tokyo, "Local", utc},
			localName:    utc,
			excludeLocal: true,
			want:         []string{tokyo, "Local"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			selected := slices.Clone(tt.selected)

			got := displayedTimezones(selected, localZone{name: tt.localName}, tt.excludeLocal, log)

			if !slices.Equal(got, tt.want) {
				t.Errorf("displayedTimezones() = %v, want %v", got, tt.want)
			}
			if !slices.Equal(selected, tt.selected) {
				t.Errorf("selected timezones changed to %v, want %v", selected, tt.selected)
			}
		})
	}
}

// Test_printTimeTable tests the printTimeTable function
func Test_printTimeTable(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	date := "2024-06-15"

	zones := timezoneDetails{
		makeTimezoneDetail("UTC"),
		makeTimezoneDetail("America/New_York"),
	}

	// Test that it doesn't panic with no highlighted hour
	printTimeTable(zones, false, -1, false, date, log)

	// Test with highlighted hour
	printTimeTable(zones, false, 12, false, date, log)

	// Test with color enabled
	printTimeTable(zones, true, 12, false, date, log)
}

// Test_configureColoredTable tests table color configuration
func Test_configureColoredTable(t *testing.T) {
	t.Parallel()
	tw := table.NewWriter()
	configureColoredTable(tw)
	// If it doesn't panic, the test passes
}

// Test_configurePlainTable tests plain table configuration
func Test_configurePlainTable(t *testing.T) {
	t.Parallel()
	tw := table.NewWriter()
	configurePlainTable(tw)
	// If it doesn't panic, the test passes
}

// Test_renderTimeTable tests the renderTimeTable function
func Test_renderTimeTable(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	timezones := []string{"UTC", "America/New_York"}
	date := "2024-06-15"
	highlight := ""

	// Create test command with required flags
	cmd := &cobra.Command{}
	cmd.Flags().String("highlight", "", "")

	err := renderTimeTable(cmd, log, timezones, localZone{}, date, false, false, highlight)
	if err != nil {
		t.Errorf("renderTimeTable failed: %v", err)
	}
}

// Test_renderTimeTable_invalidTimezone tests renderTimeTable with invalid timezone
func Test_renderTimeTable_invalidTimezone(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	timezones := []string{"Invalid/Timezone"}
	date := "2024-06-15"

	// Create test command with required flags
	cmd := &cobra.Command{}
	cmd.Flags().String("highlight", "", "")

	err := renderTimeTable(cmd, log, timezones, localZone{}, date, false, false, "")
	if err == nil {
		t.Error("Expected error for invalid timezone")
	}
}

// Test_clearScreen tests the clearScreen function
func Test_clearScreen(t *testing.T) {
	t.Parallel()
	// Just test that it doesn't panic
	clearScreen()
}

// Test_completeTimezone tests the timezone completion function
func Test_completeTimezone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		toComplete  string
		expectCount int
	}{
		{
			name:        "empty input returns all",
			toComplete:  "",
			expectCount: len(timezonesAll),
		},
		{
			name:        "America prefix",
			toComplete:  "America",
			expectCount: len(timezonesAll), // Returns all since function doesn't filter
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			completions, directive := completeTimezone(nil, nil, tt.toComplete)

			if directive != cobra.ShellCompDirectiveDefault {
				t.Errorf("Expected ShellCompDirectiveDefault, got %v", directive)
			}

			if len(completions) != tt.expectCount {
				t.Errorf("Expected %d completions, got %d", tt.expectCount, len(completions))
			}
		})
	}
}

// Test_getConfigPath tests the getConfigPath function
func Test_getConfigPath(t *testing.T) {
	tests := []struct {
		name    string
		envHome string
	}{
		{
			name:    "valid home directory",
			envHome: t.TempDir(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", tt.envHome)

			path := getConfigPath()

			if path == "" {
				t.Error("Expected non-empty path")
			}
		})
	}
}

// Test_saveUserPreferences tests the saveUserPreferences function
func Test_saveUserPreferences(t *testing.T) {
	log := logger.GetLogger()
	v := viper.New()

	configDir := setupTestHome(t)

	// Set config file
	v.SetConfigFile(filepath.Join(configDir, ".timeBuddy.yaml"))
	v.SetConfigType("yaml")

	// Set test values
	timezones := []string{"UTC", "America/New_York"}
	colorEnabled := true
	twelveHourEnabled := false

	// Call saveUserPreferences
	saveUserPreferences(v, log, colorEnabled, twelveHourEnabled, timezones)

	// Verify values were set in viper
	if !v.GetBool("color") {
		t.Error("Expected color to be true in viper")
	}
	savedTimezones := v.GetStringSlice("timezone")
	if len(savedTimezones) != 2 {
		t.Errorf("Expected 2 timezones in viper, got %d", len(savedTimezones))
	}
}

// Test_NewRootCmd_Args tests the Args validation in NewRootCmd
func Test_NewRootCmd_Args(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		setupCmd      func(*cobra.Command)
		expectError   bool
		errorContains string
	}{
		{
			name: "valid args no flags",
			setupCmd: func(cmd *cobra.Command) {
				// No flags set
			},
			expectError: false,
		},
		{
			name: "invalid date format",
			setupCmd: func(cmd *cobra.Command) {
				_ = cmd.Flags().Set("date", "not-a-date")
			},
			expectError:   true,
			errorContains: "invalid date",
		},
		{
			name: "valid date format",
			setupCmd: func(cmd *cobra.Command) {
				_ = cmd.Flags().Set("date", "2024-06-15")
			},
			expectError: false,
		},
		{
			name: "exclude-local flag",
			setupCmd: func(cmd *cobra.Command) {
				_ = cmd.Flags().Set("exclude-local", "true")
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := NewRootCmd()
			tt.setupCmd(cmd)

			err := cmd.Args(cmd, nil)

			assertError(t, err, tt.expectError, tt.errorContains)
		})
	}
}

// Test_NewRootCmd_RunE tests the RunE function of the root command
func Test_NewRootCmd_RunE(t *testing.T) {
	setupTestHome(t)

	tests := []struct {
		name          string
		setupCmd      func(*cobra.Command)
		expectError   bool
		errorContains string
	}{
		{
			name: "normal execution with valid timezone",
			setupCmd: func(cmd *cobra.Command) {
				_ = cmd.Flags().Set("timezone", "UTC")
				_ = cmd.Flags().Set("exclude-local", "true")
			},
			expectError: false,
		},
		{
			name: "invalid timezone returns error",
			setupCmd: func(cmd *cobra.Command) {
				_ = cmd.Flags().Set("timezone", "Invalid/Timezone")
				_ = cmd.Flags().Set("exclude-local", "true")
			},
			expectError:   true,
			errorContains: "invalid timezone",
		},
		{
			name: "invalid highlight with changed flag returns error",
			setupCmd: func(cmd *cobra.Command) {
				_ = cmd.Flags().Set("timezone", "UTC")
				_ = cmd.Flags().Set("exclude-local", "true")
				_ = cmd.Flags().Set("highlight", "invalid")
			},
			expectError:   true,
			errorContains: "invalid highlight",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := NewRootCmd()
			tt.setupCmd(cmd)

			// Initialize config first
			_ = cmd.PersistentPreRunE(cmd, nil)

			// Run Args validation
			if err := cmd.Args(cmd, nil); err != nil {
				if !tt.expectError {
					t.Fatalf("Args validation failed: %v", err)
				}
				return
			}

			// Run main command
			err := cmd.RunE(cmd, nil)

			assertError(t, err, tt.expectError, tt.errorContains)
		})
	}
}

// Test_parseOffset_edgeCases tests edge cases for parseOffset
func Test_parseOffset_edgeCases(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		input         string
		expectError   bool
		errorContains string
	}{
		{
			name:          "empty string",
			input:         "",
			expectError:   true,
			errorContains: "empty highlight value",
		},
		{
			name:          "empty offset part after plus",
			input:         "15+",
			expectError:   true,
			errorContains: "invalid format",
		},
		{
			name:          "invalid hour string",
			input:         "abc+5",
			expectError:   true,
			errorContains: "invalid hour",
		},
		{
			name:          "invalid offset string",
			input:         "15+abc",
			expectError:   true,
			errorContains: "invalid offset",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := parseOffset(tt.input)

			assertError(t, err, tt.expectError, tt.errorContains)
		})
	}
}

// Test_parseColonOffset_invalidMinutesRange tests invalid minute values
func Test_parseColonOffset_invalidMinutesRange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		input         string
		expectError   bool
		errorContains string
	}{
		{
			name:          "minutes too high",
			input:         "05:60",
			expectError:   true,
			errorContains: "offset minutes must be between 0 and 59",
		},
		{
			name:          "minutes negative via invalid parse",
			input:         "05:-30",
			expectError:   true,
			errorContains: "offset minutes must be between 0 and 59",
		},
		{
			name:          "too many colons",
			input:         "05:30:45",
			expectError:   true,
			errorContains: "invalid offset",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseColonOffset(tt.input)

			assertError(t, err, tt.expectError, tt.errorContains)
		})
	}
}

// Test_parseHHMMOffset_invalidMinutesRange tests invalid minute values
func Test_parseHHMMOffset_invalidMinutesRange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		input         string
		expectError   bool
		errorContains string
	}{
		{
			name:          "minutes too high",
			input:         "0560",
			expectError:   true,
			errorContains: "offset minutes must be between 0 and 59",
		},
		{
			name:          "minutes 99",
			input:         "0599",
			expectError:   true,
			errorContains: "offset minutes must be between 0 and 59",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseHHMMOffset(tt.input)

			assertError(t, err, tt.expectError, tt.errorContains)
		})
	}
}

// Test_parseOffsetMinutes tests parseOffsetMinutes function
func Test_parseOffsetMinutes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		input           string
		expectedMinutes int
		expectError     bool
		errorContains   string
	}{
		{
			name:            "simple hours",
			input:           "5",
			expectedMinutes: 300,
			expectError:     false,
		},
		{
			name:            "colon format",
			input:           "5:30",
			expectedMinutes: 330,
			expectError:     false,
		},
		{
			name:            "decimal format",
			input:           "5.5",
			expectedMinutes: 330,
			expectError:     false,
		},
		{
			name:            "HHMM format",
			input:           "0530",
			expectedMinutes: 330,
			expectError:     false,
		},
		{
			name:          "invalid hours string",
			input:         "abc",
			expectError:   true,
			errorContains: "invalid offset hours",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := parseOffsetMinutes(tt.input)

			assertError(t, err, tt.expectError, tt.errorContains)
			if tt.expectError {
				return
			}

			assertEqual(t, result, tt.expectedMinutes, "Expected %d minutes, got %d", tt.expectedMinutes, result)
		})
	}
}

// Test_bindFlags_arrayFlag tests bindFlags with array config values
func Test_bindFlags_arrayFlag(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()

	// Create a test command with an array flag
	cmd := &cobra.Command{Use: "test"}
	var timezones []string
	cmd.Flags().StringArrayVar(&timezones, "timezone", []string{}, "timezone flag")

	// Create a viper instance with an array value
	testViper := viper.New()
	testViper.Set("timezone", []any{"UTC", "America/New_York"})

	// Bind the flags
	bindFlags(cmd, testViper, log)

	// Check that the timezone flag was set with array values
	tzFlag := cmd.Flags().Lookup("timezone")
	if tzFlag == nil {
		t.Fatal("timezone flag not found")
	}
}

func Test_renderTimeTable_invalidHighlight(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	tests := []struct {
		name          string
		highlight     string
		errorContains string
	}{
		{"hour out of range", "25+0", "hour must be between 0 and 23"},
		{"offset not displayed", "9+6", "no displayed timezone"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := &cobra.Command{}
			cmd.Flags().String("highlight", "", "")
			_ = cmd.Flags().Set("highlight", tt.highlight)

			err := renderTimeTable(cmd, log, []string{"UTC"}, localZone{}, "2024-06-15", false, false, tt.highlight)

			assertError(t, err, true, tt.errorContains)
			if n := strings.Count(err.Error(), "invalid highlight specification:"); n != 1 {
				t.Errorf("expected prefix exactly once, got %d in %q", n, err.Error())
			}
		})
	}
}

// Test_printTimeTable_withCurrentDate tests printTimeTable with current date
func Test_printTimeTable_withCurrentDate(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	date := time.Now().Format(time.DateOnly)

	zones := timezoneDetails{
		makeTimezoneDetail("UTC"),
	}

	// Test with current date (should show current time in title)
	printTimeTable(zones, false, -1, false, date, log)

	// Test with twelve hour format
	printTimeTable(zones, false, -1, true, date, log)
}

// setupTestHome points HOME at a new temporary directory and creates its
// .config directory, returning the config directory path. APPDATA is pointed
// at the same directory, so getConfigPath finds it on Windows too.
func setupTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	configDir := filepath.Join(home, ".config")
	t.Setenv("APPDATA", configDir)
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("failed to create config directory: %v", err)
	}
	return configDir
}

// runRootCapture runs a fresh root command with args against a temporary HOME
// whose config file lists configTimezones (no config file when nil), resolving
// the local timezone's name as localName ("" for unresolved). It returns the
// timezone names of the rendered rows, in order, and the saved timezones.
func runRootCapture(t *testing.T, localName string, configTimezones []string, args ...string) (rows []string, saved []string) {
	t.Helper()

	configFile := filepath.Join(setupTestHome(t), ".timeBuddy.yaml")
	if configTimezones != nil {
		seed := viper.New()
		seed.SetConfigFile(configFile)
		seed.Set("timezone", configTimezones)
		if err := seed.WriteConfig(); err != nil {
			t.Fatalf("failed to seed config: %v", err)
		}
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	stdout := os.Stdout
	os.Stdout = writer
	output := make(chan string)
	go func() {
		var sb strings.Builder
		buf := make([]byte, 4096)
		for {
			n, readErr := reader.Read(buf)
			sb.Write(buf[:n])
			if readErr != nil {
				break
			}
		}
		output <- sb.String()
	}()

	cmd := newRootCmd(func() localZone { return localZone{name: localName} })
	cmd.SetArgs(args)
	execErr := cmd.Execute()

	os.Stdout = stdout
	if err := writer.Close(); err != nil {
		t.Fatalf("failed to close pipe writer: %v", err)
	}
	out := <-output
	if execErr != nil {
		t.Fatalf("command failed: %v", execErr)
	}

	rowLabel := regexp.MustCompile(`([A-Za-z_]+(?:/[A-Za-z0-9_+-]+)*) \[`)
	for _, m := range rowLabel.FindAllStringSubmatch(out, -1) {
		rows = append(rows, m[1])
	}

	read := viper.New()
	read.SetConfigFile(configFile)
	if err := read.ReadInConfig(); err != nil {
		t.Fatalf("failed to read saved config: %v", err)
	}
	return rows, read.GetStringSlice("timezone")
}

// Test_NewRootCmd_localTimezone checks that the local timezone is shown once,
// labelled with its resolved name, and never saved in place of what the user
// selected. The local timezone resolves to Etc/UTC unless localName is unresolved.
func Test_NewRootCmd_localTimezone(t *testing.T) {
	const (
		tokyo = "Asia/Tokyo"
		utc   = "Etc/UTC"
	)
	date := []string{"--date", "2024-06-15"}

	tests := []struct {
		name       string
		unresolved bool
		config     []string
		args       []string
		wantRows   []string
		wantSaved  []string
	}{
		{
			name:      "empty config with timezone flag saves only selected",
			args:      []string{"-z", tokyo},
			wantRows:  []string{utc, tokyo},
			wantSaved: []string{tokyo},
		},
		{
			name:      "empty config with no flags labels local by name",
			wantRows:  []string{utc},
			wantSaved: []string{},
		},
		{
			name:      "exclude-local hides unselected local",
			config:    []string{tokyo},
			args:      []string{"-x"},
			wantRows:  []string{tokyo},
			wantSaved: []string{tokyo},
		},
		{
			name:      "no flags shows local first without saving it",
			config:    []string{tokyo},
			wantRows:  []string{utc, tokyo},
			wantSaved: []string{tokyo},
		},
		{
			name:      "exclude-local=false shows local",
			config:    []string{tokyo},
			args:      []string{"-x=false"},
			wantRows:  []string{utc, tokyo},
			wantSaved: []string{tokyo},
		},
		{
			name:      "selecting resolved name shows local once",
			args:      []string{"-z", tokyo, "-z", utc},
			wantRows:  []string{tokyo, utc},
			wantSaved: []string{tokyo, utc},
		},
		{
			name:      "alias before resolved name shows local first",
			args:      []string{"-z", "Local", "-z", tokyo, "-z", utc},
			wantRows:  []string{utc, tokyo},
			wantSaved: []string{"Local", tokyo, utc},
		},
		{
			name:      "resolved name before alias shows local at name",
			args:      []string{"-z", tokyo, "-z", utc, "-z", "Local"},
			wantRows:  []string{tokyo, utc},
			wantSaved: []string{tokyo, utc, "Local"},
		},
		{
			name:      "selected alias keeps its position and is saved as Local",
			args:      []string{"-z", tokyo, "-z", "Local"},
			wantRows:  []string{tokyo, utc},
			wantSaved: []string{tokyo, "Local"},
		},
		{
			name:      "exclude-local does not hide selected local",
			args:      []string{"-z", tokyo, "-z", "Local", "-x"},
			wantRows:  []string{tokyo, utc},
			wantSaved: []string{tokyo, "Local"},
		},
		{
			name:      "existing config listing local is left as is",
			config:    []string{tokyo, "Local"},
			wantRows:  []string{tokyo, utc},
			wantSaved: []string{tokyo, "Local"},
		},
		{
			name:       "unresolved labels added local as Local",
			unresolved: true,
			args:       []string{"-z", tokyo},
			wantRows:   []string{"Local", tokyo},
			wantSaved:  []string{tokyo},
		},
		{
			name:       "unresolved selected alias shows local once",
			unresolved: true,
			args:       []string{"-z", "Local", "-z", tokyo},
			wantRows:   []string{"Local", tokyo},
			wantSaved:  []string{"Local", tokyo},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			localName := utc
			if tt.unresolved {
				localName = ""
			}
			rows, saved := runRootCapture(t, localName, tt.config, append(slices.Clone(date), tt.args...)...)
			if !slices.Equal(rows, tt.wantRows) {
				t.Errorf("rows = %v, want %v", rows, tt.wantRows)
			}
			if !slices.Equal(saved, tt.wantSaved) {
				t.Errorf("saved = %v, want %v", saved, tt.wantSaved)
			}
		})
	}
}

// newZoneinfoTree creates dir/zoneinfo/Asia/Tokyo as a regular file and
// returns its path. Its contents are never read.
func newZoneinfoTree(t *testing.T, dir string) string {
	t.Helper()
	return newZoneinfoFile(t, dir, "Asia/Tokyo")
}

// newZoneinfoFile creates dir/zoneinfo/<name> as a regular file and returns
// its path. Its contents are never read.
func newZoneinfoFile(t *testing.T, dir, name string) string {
	t.Helper()
	file := filepath.Join(dir, "zoneinfo", filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatalf("failed to create zoneinfo directory: %v", err)
	}
	if err := os.WriteFile(file, []byte("TZif"), 0o644); err != nil {
		t.Fatalf("failed to create zone file: %v", err)
	}
	return file
}

// newZoneinfoLink creates dir/zoneinfo/<name> as a symlink to target and
// returns its path.
func newZoneinfoLink(t *testing.T, dir, name, target string) string {
	t.Helper()
	link := filepath.Join(dir, "zoneinfo", filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatalf("failed to create zoneinfo directory: %v", err)
	}
	return newSymlink(t, filepath.Dir(link), filepath.Base(link), target)
}

// newSymlink creates a symlink at dir/name pointing to target and returns its path.
func newSymlink(t *testing.T, dir, name, target string) string {
	t.Helper()
	link := filepath.Join(dir, name)
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("failed to create symlink: %v", err)
	}
	return link
}

// Test_resolveLocalZone_fromTZOrLocaltime checks that the local timezone's
// IANA name is resolved from TZ, or from the /etc/localtime symlink when TZ is
// unset, preferring the name a link points to over its fully resolved target.
func Test_resolveLocalZone_fromTZOrLocaltime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// setup returns the TZ value (nil when unset) and the path read in
		// place of /etc/localtime, given a fresh temporary directory.
		setup    func(t *testing.T, dir string) (tz *string, localtime string)
		wantName string // "" when unresolved
	}{
		{
			name:     "TZ name",
			setup:    tzOnly("Asia/Tokyo"),
			wantName: "Asia/Tokyo",
		},
		{
			name:     "TZ name with leading colon",
			setup:    tzOnly(":Asia/Tokyo"),
			wantName: "Asia/Tokyo",
		},
		{
			name:     "TZ UTC",
			setup:    tzOnly("UTC"),
			wantName: "UTC",
		},
		{
			name:     "TZ empty resolves to UTC",
			setup:    tzOnly(""),
			wantName: "UTC",
		},
		{
			name:     "TZ colon only resolves to UTC",
			setup:    tzOnly(":"),
			wantName: "UTC",
		},
		{
			name:  "TZ garbage is unresolved",
			setup: tzOnly("garbage"),
		},
		{
			name:  "TZ Local alias is unresolved",
			setup: tzOnly("Local"),
		},
		{
			name: "TZ absolute zoneinfo path",
			setup: func(t *testing.T, dir string) (*string, string) {
				tz := newZoneinfoTree(t, dir)
				return &tz, filepath.Join(dir, "missing")
			},
			wantName: "Asia/Tokyo",
		},
		{
			name: "TZ colon path through a symlink",
			setup: func(t *testing.T, dir string) (*string, string) {
				link := newSymlink(t, dir, "localtime", newZoneinfoTree(t, dir))
				tz := ":" + link
				return &tz, filepath.Join(dir, "missing")
			},
			wantName: "Asia/Tokyo",
		},
		{
			name: "TZ path without zoneinfo segment is unresolved",
			setup: func(t *testing.T, dir string) (*string, string) {
				tz := filepath.Join(dir, "Asia", "Tokyo")
				if err := os.MkdirAll(filepath.Dir(tz), 0o755); err != nil {
					t.Fatalf("failed to create directory: %v", err)
				}
				if err := os.WriteFile(tz, []byte("TZif"), 0o644); err != nil {
					t.Fatalf("failed to create zone file: %v", err)
				}
				return &tz, filepath.Join(dir, "missing")
			},
		},
		{
			name: "TZ path to an unknown zoneinfo name is unresolved",
			setup: func(t *testing.T, dir string) (*string, string) {
				tz := filepath.Join(dir, "zoneinfo", "Not", "AZone")
				if err := os.MkdirAll(filepath.Dir(tz), 0o755); err != nil {
					t.Fatalf("failed to create directory: %v", err)
				}
				if err := os.WriteFile(tz, []byte("TZif"), 0o644); err != nil {
					t.Fatalf("failed to create zone file: %v", err)
				}
				return &tz, filepath.Join(dir, "missing")
			},
		},
		{
			name: "TZ missing path is unresolved",
			setup: func(t *testing.T, dir string) (*string, string) {
				tz := filepath.Join(dir, "zoneinfo", "Asia", "Tokyo")
				return &tz, filepath.Join(dir, "missing")
			},
		},
		{
			name: "TZ set does not fall through to localtime",
			setup: func(t *testing.T, dir string) (*string, string) {
				tz := "garbage"
				return &tz, newSymlink(t, dir, "localtime", newZoneinfoTree(t, dir))
			},
		},
		{
			name: "TZ unset with localtime symlink",
			setup: func(t *testing.T, dir string) (*string, string) {
				return nil, newSymlink(t, dir, "localtime", newZoneinfoTree(t, dir))
			},
			wantName: "Asia/Tokyo",
		},
		{
			name: "TZ unset with localtime regular file is unresolved",
			setup: func(t *testing.T, dir string) (*string, string) {
				// A regular file, even inside a zoneinfo tree, is not followed.
				return nil, newZoneinfoTree(t, dir)
			},
		},
		{
			name: "TZ unset with missing localtime is unresolved",
			setup: func(t *testing.T, dir string) (*string, string) {
				return nil, filepath.Join(dir, "localtime")
			},
		},
		{
			name: "TZ unset with localtime linking to an alias link keeps the alias",
			setup: func(t *testing.T, dir string) (*string, string) {
				alias := newZoneinfoLink(t, dir, "US/Eastern", newZoneinfoFile(t, dir, "America/New_York"))
				return nil, newSymlink(t, dir, "localtime", alias)
			},
			wantName: "US/Eastern",
		},
		{
			name: "TZ unset with localtime linking to UTC keeps UTC",
			setup: func(t *testing.T, dir string) (*string, string) {
				alias := newZoneinfoLink(t, dir, "UTC", newZoneinfoFile(t, dir, "Etc/UTC"))
				return nil, newSymlink(t, dir, "localtime", alias)
			},
			wantName: "UTC",
		},
		{
			name: "TZ unset with relative localtime target",
			setup: func(t *testing.T, dir string) (*string, string) {
				newZoneinfoTree(t, dir)
				etc := filepath.Join(dir, "etc")
				if err := os.Mkdir(etc, 0o755); err != nil {
					t.Fatalf("failed to create etc directory: %v", err)
				}
				return nil, newSymlink(t, etc, "localtime", filepath.Join("..", "zoneinfo", "Asia", "Tokyo"))
			},
			wantName: "Asia/Tokyo",
		},
		{
			name: "TZ unset with link chain falls back to the final target",
			setup: func(t *testing.T, dir string) (*string, string) {
				middle := newSymlink(t, dir, "middle", newZoneinfoTree(t, dir))
				return nil, newSymlink(t, dir, "localtime", middle)
			},
			wantName: "Asia/Tokyo",
		},
		{
			name: "TZ path linking to an alias link keeps the alias",
			setup: func(t *testing.T, dir string) (*string, string) {
				alias := newZoneinfoLink(t, dir, "US/Eastern", newZoneinfoFile(t, dir, "America/New_York"))
				tz := newSymlink(t, dir, "localtime", alias)
				return &tz, filepath.Join(dir, "missing")
			},
			wantName: "US/Eastern",
		},
		{
			name: "TZ unset with symlink target outside zoneinfo is unresolved",
			setup: func(t *testing.T, dir string) (*string, string) {
				target := filepath.Join(dir, "Tokyo")
				if err := os.WriteFile(target, []byte("TZif"), 0o644); err != nil {
					t.Fatalf("failed to create zone file: %v", err)
				}
				return nil, newSymlink(t, dir, "localtime", target)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tz, localtime := tt.setup(t, t.TempDir())
			lookupEnv := func(key string) (string, bool) {
				if key != "TZ" || tz == nil {
					return "", false
				}
				return *tz, true
			}

			got := resolveLocalZone(lookupEnv, localtime)
			if got != (localZone{name: tt.wantName}) {
				t.Errorf("resolveLocalZone() = %+v, want name %q", got, tt.wantName)
			}
		})
	}
}

// tzOnly returns a resolver test setup with TZ set to tz and no localtime file.
func tzOnly(tz string) func(t *testing.T, dir string) (*string, string) {
	return func(t *testing.T, dir string) (*string, string) {
		return &tz, filepath.Join(dir, "missing")
	}
}

// Test_processTimezones_localAlias checks that the Local alias is labelled
// with the local timezone's resolved name, or stays labelled Local when
// unresolved, and always shows the local clock's UTC offsets rather than
// those of the timezone its resolved name loads.
func Test_processTimezones_localAlias(t *testing.T) {
	t.Parallel()
	log := logger.GetLogger()
	const date = "2024-06-15"

	localClock, err := getZoneInfo("Local", date, log)
	if err != nil {
		t.Fatalf("failed to load the local clock: %v", err)
	}
	wantOffsets := formatUTCOffsets(localClock)

	tests := []struct {
		name      string
		localName string
		wantName  string
	}{
		{
			name:      "resolved name labels the alias",
			localName: "Asia/Tokyo",
			wantName:  "Asia/Tokyo",
		},
		{
			name:      "unresolved keeps the Local label",
			localName: "",
			wantName:  "Local",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			zones, err := processTimezones([]string{"Local", "Europe/London"}, localZone{name: tt.localName}, date, log)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(zones) != 2 {
				t.Fatalf("expected 2 zones, got %d", len(zones))
			}
			assertEqual(t, zones[0].name, tt.wantName, "local row name = %q, want %q", zones[0].name, tt.wantName)
			assertEqual(t, zones[1].name, "Europe/London", "second row name = %q, want %q", zones[1].name, "Europe/London")
			got := formatUTCOffsets(zones[0])
			assertEqual(t, got, wantOffsets, "local row offsets = %q, want %q", got, wantOffsets)
		})
	}
}
