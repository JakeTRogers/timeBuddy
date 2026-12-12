// Copyright © 2025 Jake Rogers <code@supportoss.org>

// Package cmd provides CLI commands for timeBuddy using Cobra.
package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/JakeTRogers/timeBuddy/v2/logger"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// replaceHyphenWithCamelCase controls viper config name conversion.
// Set to true if config file uses camelCase instead of hyphenated keys.
const replaceHyphenWithCamelCase = false

// timezoneDetail holds timezone information for display.
// Its UTC offset is read per hour column from hours, since it can change during the display date.
type timezoneDetail struct {
	name        string
	currentTime time.Time
	hours       []time.Time
}

// timezoneDetails is a slice of timezoneDetail for table rendering.
type timezoneDetails []timezoneDetail

// NewRootCmd creates and returns a new root command with all flags and subcommands configured.
// Each call returns a fresh instance for test isolation.
func NewRootCmd() *cobra.Command {
	return newRootCmd(localTimezone)
}

// newRootCmd creates the root command, identifying the local timezone with resolveLocal.
func newRootCmd(resolveLocal func() localZone) *cobra.Command {
	// Flag variables local to this command instance
	var (
		colorEnabled      bool
		highlight         string
		liveMode          bool
		liveInterval      int
		twelveHourEnabled bool
		date              string
		timezones         []string
		v                 = viper.New()
		log               = logger.GetLogger()
	)

	rootCmd := &cobra.Command{
		Use:     "timeBuddy",
		Version: "v2.0.10",
		Short:   "CLI version of World Time Buddy",
		Long: `timeBuddy is a Command Line Interface (CLI) tool designed to display the current time across multiple time zones. This
tool is particularly useful for scheduling meetings with participants in various time zones. By default, timeBuddy
includes your local time zone in its output. You can exclude your local time zone using the --exclude-local flag.

timeBuddy saves your most recent time zone selections in a configuration file. This feature ensures that you need to
specify your preferred time zones only once. The order in which you specify the time zones is retained and reflected in
the table output. You can find the configuration file at the following locations:

  - Linux/Mac: $HOME/.config/.timeBuddy.yaml
  - Windows: %APPDATA%\.timeBuddy.yaml

Examples:

  # Display your local time zone or those saved in the config file from your last session:
  $ timeBuddy

  # Display the current time for a selection of time zones:
  $ timeBuddy --timezone America/New_York --timezone Europe/Vilnius --timezone Australia/Sydney

  # Display Time for a specific date and highlight 3pm AEDT(useful for Daylight Saving Time changes):
  $ timeBuddy --date 2023-11-05 --highlight 15+11

  # Exclude your local time zone from the output:
   $ timeBuddy --exclude-local --timezone --timezone Europe/London --timezone Asia/Tokyo

  # Enable colorized table output:
   $ timeBuddy --color

  # Enable live mode to continuously update the display:
   $ timeBuddy --live

  # Enable live mode with a custom refresh interval (every 5 seconds):
   $ timeBuddy --live --interval 5

Learn More:
  To submit feature requests, bugs, or to check for new versions, visit https://github.com/JakeTRogers/timeBuddy`,
	}

	// validateArgs validates command arguments before execution.
	validateArgs := func(cmd *cobra.Command, args []string) error {
		log.Trace().Msg("validating command arguments")

		if err := validateLiveDateExclusion(cmd); err != nil {
			return err
		}

		if cmd.Flags().Changed("date") {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return fmt.Errorf("invalid date %q: %w", date, err)
			}
		}

		return nil
	}

	// persistentPreRunE initializes configuration before command execution.
	persistentPreRunE := func(cmd *cobra.Command, args []string) error {
		return initializeConfig(cmd, v, log)
	}

	// runRoot executes the main timeBuddy command logic.
	runRoot := func(cmd *cobra.Command, args []string) error {
		local := resolveLocal()
		if wizardMode, _ := cmd.Flags().GetBool("wizard"); wizardMode {
			return handleWizardMode(v, log, local, &timezones)
		}

		for k, val := range v.AllSettings() {
			log.Debug().Str(k, fmt.Sprintf("%v", val)).Msg("viper setting")
		}

		timezones = deduplicateSlice(timezones)
		saveUserPreferences(v, log, colorEnabled, twelveHourEnabled, timezones)

		excludeLocal, err := cmd.Flags().GetBool("exclude-local")
		if err != nil {
			return fmt.Errorf("failed to read exclude-local flag: %w", err)
		}
		displayed := displayedTimezones(timezones, local, excludeLocal, log)
		log.Debug().Strs("timezones", displayed).Msg("timezones to display")

		if liveMode {
			return runLiveMode(cmd, log, &displayed, local, &date, colorEnabled, twelveHourEnabled, &highlight)
		}

		zones, err := processTimezones(displayed, local, date, log)
		if err != nil {
			return err
		}

		highlightHour, err := processHighlightFlag(cmd, zones, highlight, log)
		if err != nil {
			return fmt.Errorf("invalid highlight specification: %w", err)
		}

		printTimeTable(zones, colorEnabled, highlightHour, twelveHourEnabled, date, log)
		return nil
	}

	rootCmd.Args = validateArgs
	rootCmd.PersistentPreRunE = persistentPreRunE
	rootCmd.RunE = runRoot

	rootCmd.SetVersionTemplate(`{{printf "timeBuddy %s\n" .Version}}`)

	// Display flags
	rootCmd.Flags().BoolVarP(&colorEnabled, "color", "c", false, "enable colorized table output. If previously enabled, use --color=false to disable it,")
	rootCmd.Flags().StringVarP(&date, "date", "d", time.Now().Format(time.DateOnly), "``date to use for time conversion. Expects YYYY-MM-DD format. Defaults to current date/time.")
	rootCmd.Flags().StringVarP(&highlight, "highlight", "H", "", "highlight hour column (0-23), optionally with UTC offset (e.g., '15+11' or '9-4')")
	rootCmd.Flags().BoolVarP(&twelveHourEnabled, "twelve-hour", "t", false, "use 12-hour time format instead of 24-hour. If previously enabled, use --twelve-hour=false to disable it.")

	// Live mode flags
	rootCmd.Flags().BoolVarP(&liveMode, "live", "l", false, "enable live mode to continuously refresh the time display (press Ctrl+C to exit)")
	rootCmd.Flags().IntVarP(&liveInterval, "interval", "i", 1, "refresh interval in seconds for live mode")

	// Timezone selection flags
	rootCmd.Flags().BoolP("exclude-local", "x", false, "disable default behavior of including local timezone in output")
	rootCmd.Flags().BoolP("wizard", "w", false, "launch interactive timezone selector wizard")
	rootCmd.Flags().StringArrayVarP(&timezones, "timezone", "z", []string{}, "``timezone to use for time conversion. Accepts timezone name, like America/New_York. Can be used multiple times.")

	// Logging flags
	rootCmd.PersistentFlags().CountP("verbose", "v", "``increase logging verbosity, 1=warn, 2=info, 3=debug, 4=trace")

	// Mutual exclusion
	rootCmd.MarkFlagsMutuallyExclusive("live", "date")

	// Tab completion for timezone flag
	if err := rootCmd.RegisterFlagCompletionFunc("timezone", completeTimezone); err != nil {
		log.Error().Err(err).Msg("failed to register timezone completion")
	}

	// Add subcommands
	rootCmd.AddCommand(NewListCmd())
	rootCmd.AddCommand(newWizardCmd(v, resolveLocal))

	return rootCmd
}

// initializeConfig initializes Viper configuration for the root command.
// It sets up the config file path, reads the config file if there is one, and
// binds command flags to configuration values.
func initializeConfig(cmd *cobra.Command, v *viper.Viper, log *zerolog.Logger) error {
	verboseCount, _ := cmd.Flags().GetCount("verbose")
	logger.SetLogLevel(verboseCount)

	log.Info().Int("verbosity", verboseCount).Msg("initializing configuration")

	configName := ".timeBuddy"
	configType := "yaml"
	v.SetConfigName(configName)
	v.SetConfigType(configType)

	configPath := getConfigPath()
	if err := os.MkdirAll(configPath, 0o755); err != nil {
		return fmt.Errorf("unable to create config directory: %w", err)
	}

	configFile := filepath.Join(configPath, configName+"."+configType)
	log.Debug().Str("configPath", configPath).Str("configFile", configFile).Msg("config file location")

	v.AddConfigPath(configPath)
	v.SetConfigFile(configFile)

	err := v.ReadInConfig()
	switch {
	case err == nil:
		log.Debug().Str("configFile", configFile).Msg("config file loaded")
	case errors.Is(err, fs.ErrNotExist):
		// Normal on the first run: saving the preferences creates the file.
		log.Info().Str("configFile", configFile).Msg("no config file yet")
	case savesPreferences(cmd):
		// Going on would replace the file, and the preferences in it, with the defaults.
		cmd.SilenceUsage = true // the usage text would bury the error
		return fmt.Errorf("reading config file %s: %w; fix or delete the file, then try again", configFile, err)
	default:
		log.Error().Err(err).Msg("failed to read config file")
	}

	v.SetEnvPrefix("TIMEBUDDY")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	v.AutomaticEnv()

	bindFlags(cmd, v, log)

	return nil
}

// savesPreferences reports whether cmd writes the config file. Only the root command and the wizard
// do; the rest, such as list and shell completion, work without it.
func savesPreferences(cmd *cobra.Command) bool {
	return !cmd.HasParent() || cmd.Name() == "wizard"
}

// getConfigPath returns the platform-appropriate config directory path.
func getConfigPath() string {
	if runtime.GOOS == "windows" {
		return os.Getenv("APPDATA")
	}
	return filepath.Join(os.Getenv("HOME"), ".config")
}

// bindFlags binds command flags to Viper configuration values.
// It applies config file values to flags that haven't been explicitly set.
func bindFlags(cmd *cobra.Command, v *viper.Viper, log *zerolog.Logger) {
	log.Debug().Msg("binding flags to viper config")

	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		configName := f.Name
		if replaceHyphenWithCamelCase {
			configName = strings.ReplaceAll(f.Name, "-", "")
		}

		log.Trace().Str("flag", f.Name).Str("configName", configName).Bool("changed", f.Changed).Msg("processing flag")

		if f.Changed || !v.IsSet(configName) {
			return
		}

		val := v.Get(configName)
		if arr, ok := val.([]any); ok {
			for _, item := range arr {
				if err := cmd.Flags().Set(f.Name, fmt.Sprintf("%v", item)); err != nil {
					log.Error().Err(err).Str("flag", f.Name).Msg("failed to set array flag from config")
				}
			}
			return
		}

		if err := cmd.Flags().Set(f.Name, fmt.Sprintf("%v", val)); err != nil {
			log.Error().Err(err).Str("flag", f.Name).Msg("failed to set flag from config")
		}
	})
}

// getZoneInfo returns timezone details for the given timezone and date.
// It validates the timezone and date, then computes the hours of the display date.
func getZoneInfo(timezone string, date string, log *zerolog.Logger) (timezoneDetail, error) {
	log.Trace().Str("timezone", timezone).Str("date", date).Msg("getting zone info")

	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return timezoneDetail{}, fmt.Errorf("invalid timezone %q: %w", timezone, err)
	}

	parsedDate, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return timezoneDetail{}, fmt.Errorf("invalid date %q: %w", date, err)
	}

	var zone timezoneDetail
	zone.name = timezone

	// Use current time if date matches today, otherwise use midnight
	if date == time.Now().Format(time.DateOnly) {
		zone.currentTime = time.Now().In(loc)
	} else {
		zone.currentTime = time.Date(parsedDate.Year(), parsedDate.Month(), parsedDate.Day(), 0, 0, 0, 0, loc)
	}

	hours, err := getHours(date, loc, log)
	if err != nil {
		return timezoneDetail{}, fmt.Errorf("failed to get hours for timezone %q: %w", timezone, err)
	}
	zone.hours = hours

	log.Debug().
		Str("timezone", zone.name).
		Str("currentTime", zone.currentTime.String()).
		Str("utcOffsets", formatUTCOffsets(zone)).
		Msg("zone info computed")

	return zone, nil
}

// getHours returns 24 hours for the given date in the specified timezone.
// Each hour represents the time at that UTC hour converted to the location.
func getHours(date string, location *time.Location, log *zerolog.Logger) ([]time.Time, error) {
	log.Trace().Str("date", date).Str("location", location.String()).Msg("computing hours for day")

	d, err := time.ParseInLocation(time.DateOnly, date, time.UTC)
	if err != nil {
		return nil, fmt.Errorf("failed to parse date %q: %w", date, err)
	}

	startUTC := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	hours := make([]time.Time, 24)
	for i := range hours {
		hours[i] = startUTC.Add(time.Duration(i) * time.Hour).In(location)
	}

	return hours, nil
}

// formatHours formats the hours for display in the time table.
// When twelveHourEnabled is true, uses 12-hour format with am/pm.
func formatHours(z timezoneDetail, twelveHourEnabled bool) []any {
	hours := make([]any, len(z.hours))
	for i, t := range z.hours {
		hour24 := t.Hour()
		if hour24 == 0 {
			hours[i] = t.Format("Mon")
			continue
		}

		if !twelveHourEnabled {
			hours[i] = fmt.Sprintf("%2d", hour24)
			continue
		}

		var meridiem string
		displayHour := hour24
		switch {
		case hour24 == 12:
			displayHour = 12
			meridiem = "pm"
		case hour24 > 12:
			displayHour = hour24 - 12
			meridiem = "pm"
		default:
			meridiem = "am"
		}
		hours[i] = fmt.Sprintf("%2d\n%s", displayHour, meridiem)
	}
	return hours
}

// utcOffset is the abbreviation and UTC offset a timezone has at one moment.
type utcOffset struct {
	abbreviation  string
	offsetMinutes int
}

// utcOffsetAt returns the abbreviation and UTC offset the timezone has in the given hour column.
func (z timezoneDetail) utcOffsetAt(column int) utcOffset {
	abbreviation, offsetSeconds := z.hours[column].Zone()
	return utcOffset{abbreviation: abbreviation, offsetMinutes: offsetSeconds / 60}
}

// utcOffsets returns each distinct abbreviation and UTC offset the timezone has across
// its hour columns, in the order they occur.
func (z timezoneDetail) utcOffsets() []utcOffset {
	var result []utcOffset
	for i := range z.hours {
		o := z.utcOffsetAt(i)
		if len(result) == 0 || result[len(result)-1] != o {
			result = append(result, o)
		}
	}
	return result
}

// formatOffset formats a UTC offset in minutes as a string with sign (e.g., "+5", "-8", "+5:30").
func formatOffset(offsetMinutes int) string {
	sign := "+"
	if offsetMinutes < 0 {
		sign = "-"
		offsetMinutes = -offsetMinutes
	}

	hours := offsetMinutes / 60
	minutes := offsetMinutes % 60

	if minutes == 0 {
		return fmt.Sprintf("%s%d", sign, hours)
	}
	return fmt.Sprintf("%s%d:%02d", sign, hours, minutes)
}

// formatUTCOffsets lists each abbreviation and UTC offset the timezone has during the
// display date, in the order they occur (e.g., "EDT,-4 → EST,-5").
func formatUTCOffsets(z timezoneDetail) string {
	utcOffsets := z.utcOffsets()
	parts := make([]string, len(utcOffsets))
	for i, o := range utcOffsets {
		parts[i] = o.abbreviation + "," + formatOffset(o.offsetMinutes)
	}
	return strings.Join(parts, " → ")
}

// formatRowLabel creates the label for a timezone row in the table.
// Shows timezone name and its abbreviations and UTC offsets during the display date.
// For the current date, also shows the current local time.
func formatRowLabel(z timezoneDetail, date string) string {
	label := fmt.Sprintf("%s [%s]", z.name, formatUTCOffsets(z))

	if date != time.Now().Format(time.DateOnly) {
		return label
	}
	return label + "\n" + z.currentTime.Format("Monday, Jan 2 3:04PM")
}

// parseOffset parses a highlight string like "hour+offset" or "hour-offset".
// Returns the hour (0-23), offset in minutes, and any parsing error.
func parseOffset(input string) (hour int, offsetMinutes int, err error) {
	if input == "" {
		return 0, 0, fmt.Errorf("empty highlight value")
	}

	sep := strings.IndexAny(input[1:], "+-")
	if sep != -1 {
		sep++ // account for slicing from index 1
	}

	if sep == -1 {
		hour, err = strconv.Atoi(input)
		return hour, 0, err
	}

	hourStr := input[:sep]
	offsetStr := input[sep+1:]
	if hourStr == "" || offsetStr == "" {
		return 0, 0, fmt.Errorf("invalid format, expected hour±offset")
	}

	hour, err = strconv.Atoi(hourStr)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid hour: %w", err)
	}

	sign := 1
	if input[sep] == '-' {
		sign = -1
	}

	offsetMinutes, err = parseOffsetMinutes(offsetStr)
	if err != nil {
		return 0, 0, err
	}

	return hour, offsetMinutes * sign, nil
}

// validateLiveDateExclusion ensures --live and --date are not both set.
func validateLiveDateExclusion(cmd *cobra.Command) error {
	if cmd.Flags().Changed("live") && cmd.Flags().Changed("date") {
		return fmt.Errorf("the --live and --date flags are mutually exclusive")
	}
	return nil
}

// parseOffsetMinutes parses an offset string and returns total minutes.
// Supports formats: "11" (hours), "5.5" (decimal hours), "5:30" (HH:MM), "0530" (HHMM).
func parseOffsetMinutes(part string) (int, error) {
	if strings.Contains(part, ":") {
		return parseColonOffset(part)
	}

	if strings.Contains(part, ".") {
		return parseDecimalOffset(part)
	}

	if len(part) == 4 {
		return parseHHMMOffset(part)
	}

	hours, err := strconv.Atoi(part)
	if err != nil {
		return 0, fmt.Errorf("invalid offset hours: %w", err)
	}
	return hours * 60, nil
}

// parseColonOffset parses "HH:MM" format offset.
func parseColonOffset(part string) (int, error) {
	pieces := strings.Split(part, ":")
	if len(pieces) != 2 {
		return 0, fmt.Errorf("invalid offset, expected HH:MM")
	}

	hours, err := strconv.Atoi(pieces[0])
	if err != nil {
		return 0, fmt.Errorf("invalid offset hours: %w", err)
	}

	minutes, err := strconv.Atoi(pieces[1])
	if err != nil {
		return 0, fmt.Errorf("invalid offset minutes: %w", err)
	}

	if minutes < 0 || minutes >= 60 {
		return 0, fmt.Errorf("offset minutes must be between 0 and 59")
	}
	return hours*60 + minutes, nil
}

// parseDecimalOffset parses decimal hour offset (e.g., "5.5" = 5h30m).
func parseDecimalOffset(part string) (int, error) {
	value, err := strconv.ParseFloat(part, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid offset: %w", err)
	}
	return int(math.Round(value * 60)), nil
}

// parseHHMMOffset parses "HHMM" format without colon (e.g., "0530").
func parseHHMMOffset(part string) (int, error) {
	hoursPart := part[:len(part)-2]
	minutesPart := part[len(part)-2:]

	hours, err := strconv.Atoi(hoursPart)
	if err != nil {
		return 0, fmt.Errorf("invalid offset hours: %w", err)
	}

	minutes, err := strconv.Atoi(minutesPart)
	if err != nil {
		return 0, fmt.Errorf("invalid offset minutes: %w", err)
	}

	if minutes < 0 || minutes >= 60 {
		return 0, fmt.Errorf("offset minutes must be between 0 and 59")
	}
	return hours*60 + minutes, nil
}

// parseHighlightFlag parses the highlight flag and returns the UTC hour column index.
// Returns -1 if no highlight is specified.
func parseHighlightFlag(highlight string, zones timezoneDetails) (int, error) {
	if highlight == "" {
		return -1, nil
	}

	hour, offsetMinutes, err := parseOffset(highlight)
	if err != nil {
		return -1, fmt.Errorf("invalid format: %w", err)
	}

	if hour < 0 || hour > 23 {
		return -1, fmt.Errorf("hour must be between 0 and 23")
	}

	highlightMinutesUTC := ((hour * 60) - offsetMinutes) % (24 * 60)
	if highlightMinutesUTC < 0 {
		highlightMinutesUTC += 24 * 60
	}

	// Round to the nearest hour column
	roundedHour := int(math.Round(float64(highlightMinutesUTC)/60.0)) % 24

	// Validate a displayed timezone has the offset in that column
	if !hasTimezoneWithOffset(zones, roundedHour, offsetMinutes) {
		return -1, fmt.Errorf("no displayed timezone with UTC offset of %+d minutes", offsetMinutes)
	}

	return roundedHour, nil
}

// hasTimezoneWithOffset checks if any displayed timezone has the given UTC offset in the given hour column.
func hasTimezoneWithOffset(zones timezoneDetails, column int, offsetMinutes int) bool {
	for _, z := range zones {
		if z.utcOffsetAt(column).offsetMinutes == offsetMinutes {
			return true
		}
	}
	return false
}

// printTimeTable renders the timezone table to stdout.
// Uses go-pretty for table formatting with optional color styling.
func printTimeTable(zones timezoneDetails, colorEnabled bool, highlightHour int, twelveHourEnabled bool, date string, log *zerolog.Logger) {
	log.Debug().Int("zoneCount", len(zones)).Bool("color", colorEnabled).Int("highlightHour", highlightHour).Msg("rendering time table")

	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)

	if colorEnabled {
		configureColoredTable(t)
	} else {
		configurePlainTable(t)
	}

	t.Style().Title.Align = text.AlignCenter

	// Set highlight column: explicit highlight overrides current hour
	if highlightHour > -1 {
		t.SetIndexColumn(highlightHour + 2) // +2: first col=timezone, hours start at 0
	} else if date == time.Now().Format(time.DateOnly) {
		t.SetIndexColumn(time.Now().UTC().Hour() + 2)
	}

	// Set title based on whether viewing current date or a specific date
	if date != time.Now().Format(time.DateOnly) {
		d, _ := time.Parse(time.DateOnly, date)
		t.SetTitle("Showing Time For: %s", d.Format("Monday, January 2, 2006 MST"))
	} else {
		t.SetTitle("Current Local Time: %s", time.Now().Format("Monday, January 2, 2006 3:04:05 PM MST"))
	}

	for _, z := range zones {
		hours := formatHours(z, twelveHourEnabled)
		rowLabel := formatRowLabel(z, date)
		row := append([]any{rowLabel}, hours...)
		t.AppendRow(row)
	}

	t.Render()
	log.Info().Int("zoneCount", len(zones)).Msg("time table rendered")
}

// configureColoredTable applies colored style to the table.
func configureColoredTable(t table.Writer) {
	t.SetStyle(table.StyleColoredBlackOnBlueWhite)
	t.Style().Title.Colors = text.Colors{text.BgHiBlue, text.FgHiWhite}
	t.Style().Color.IndexColumn = text.Colors{text.BgHiBlue, text.FgHiWhite, text.Bold}
	t.Style().Color.RowAlternate = text.Colors{text.Color(30), text.Color(47)}
}

// configurePlainTable applies non-colored style to the table.
func configurePlainTable(t table.Writer) {
	t.SetStyle(table.StyleRounded)
	t.Style().Options.DoNotColorBordersAndSeparators = true
	t.Style().Options.SeparateColumns = false
	t.Style().Options.SeparateRows = true
	t.Style().Color.IndexColumn = text.Colors{text.FgHiBlue, text.Bold}
}

// deduplicateSlice removes duplicates from a string slice while preserving order.
func deduplicateSlice(s []string) []string {
	result := make([]string, 0, len(s))
	seen := make(map[string]struct{}, len(s))

	for _, v := range s {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		result = append(result, v)
	}
	return result
}

// displayedTimezones returns the timezones to display: the selected timezones,
// preceded by the Local alias when the local timezone is not one of them. When
// the selected timezones name the local timezone more than once, only the first
// is kept. excludeLocal (--exclude-local) stops an unselected local timezone
// being added. The selected timezones are left unchanged, so the local
// timezone is never saved.
func displayedTimezones(selected []string, local localZone, excludeLocal bool, log *zerolog.Logger) []string {
	first := slices.IndexFunc(selected, local.isNamedBy)
	if first == -1 && excludeLocal {
		log.Debug().Msg("local timezone excluded from display")
		return selected
	}
	if first == -1 {
		log.Debug().Str("localTimezone", local.name).Msg("adding local timezone to display")
		return append([]string{localAlias}, selected...)
	}

	log.Debug().Str("localTimezone", local.name).Int("position", first).Msg("local timezone already selected")
	displayed := make([]string, 0, len(selected))
	for i, tz := range selected {
		if i != first && local.isNamedBy(tz) {
			continue
		}
		displayed = append(displayed, tz)
	}
	return displayed
}

// handleWizardMode runs the interactive timezone selector.
func handleWizardMode(v *viper.Viper, log *zerolog.Logger, local localZone, timezones *[]string) error {
	log.Info().Msg("launching interactive timezone wizard")

	selected, err := runWizard(v, log, local)
	if err != nil {
		return fmt.Errorf("wizard failed: %w", err)
	}

	if selected == nil {
		log.Info().Msg("wizard cancelled, no changes saved")
		return nil
	}

	*timezones = selected
	v.Set("timezone", selected)
	if err := v.WriteConfig(); err != nil {
		log.Error().Err(err).Msg("failed to save config")
	} else {
		log.Info().Int("count", len(selected)).Msg("timezone selections saved")
	}
	return nil
}

// clearScreen clears the terminal using ANSI escape codes.
func clearScreen() {
	fmt.Print("\033[H\033[2J")
}

// runLiveMode continuously refreshes the time table at the configured interval.
func runLiveMode(cmd *cobra.Command, log *zerolog.Logger, timezones *[]string, local localZone, date *string, colorEnabled, twelveHourEnabled bool, highlight *string) error {
	liveInterval, _ := cmd.Flags().GetInt("interval")
	log.Info().Int("interval", liveInterval).Msg("starting live mode")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	ticker := time.NewTicker(time.Duration(liveInterval) * time.Second)
	defer ticker.Stop()

	if err := renderTimeTable(cmd, log, *timezones, local, *date, colorEnabled, twelveHourEnabled, *highlight); err != nil {
		return err
	}

	fmt.Println("\nLive mode active. Press Ctrl+C to exit.")

	for {
		select {
		case <-sigChan:
			log.Info().Msg("exiting live mode")
			fmt.Println("\nExiting live mode...")
			return nil
		case <-ticker.C:
			clearScreen()
			if err := renderTimeTable(cmd, log, *timezones, local, *date, colorEnabled, twelveHourEnabled, *highlight); err != nil {
				log.Error().Err(err).Msg("failed to render time table")
			}
			fmt.Println("\nLive mode active. Press Ctrl+C to exit.")
		}
	}
}

// renderTimeTable processes timezones and renders the table.
func renderTimeTable(cmd *cobra.Command, log *zerolog.Logger, timezones []string, local localZone, date string, colorEnabled, twelveHourEnabled bool, highlight string) error {
	zones, err := processTimezones(timezones, local, date, log)
	if err != nil {
		return err
	}
	highlightHour, err := processHighlightFlag(cmd, zones, highlight, log)
	if err != nil {
		return fmt.Errorf("invalid highlight specification: %w", err)
	}
	printTimeTable(zones, colorEnabled, highlightHour, twelveHourEnabled, date, log)
	return nil
}

// Execute runs the root command. Called from main.
func Execute() {
	if err := NewRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

// completeTimezone provides tab completion for the timezone flag.
func completeTimezone(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return timezonesAll, cobra.ShellCompDirectiveDefault
}

// saveUserPreferences persists current preferences to the config file.
func saveUserPreferences(v *viper.Viper, log *zerolog.Logger, colorEnabled, twelveHourEnabled bool, timezones []string) {
	log.Debug().Bool("color", colorEnabled).Bool("twelveHour", twelveHourEnabled).Int("timezoneCount", len(timezones)).Msg("saving user preferences")

	v.Set("color", colorEnabled)
	v.Set("timezone", timezones)
	v.Set("twelve-hour", twelveHourEnabled)

	if err := v.WriteConfig(); err != nil {
		log.Error().Err(err).Msg("failed to save preferences")
	} else {
		log.Debug().Msg("preferences saved successfully")
	}
}

// processTimezones collects timezone information for all displayed timezones.
// The Local alias keeps the local clock and is shown under its row name.
func processTimezones(timezones []string, local localZone, date string, log *zerolog.Logger) (timezoneDetails, error) {
	log.Debug().Int("count", len(timezones)).Msg("processing timezones")

	zones := make(timezoneDetails, 0, len(timezones))
	for _, tz := range timezones {
		zone, err := getZoneInfo(tz, date, log)
		if err != nil {
			return nil, fmt.Errorf("failed to process timezone %q: %w", tz, err)
		}
		zone.name = local.rowName(tz)
		zones = append(zones, zone)
	}

	log.Info().Int("count", len(zones)).Msg("timezones processed successfully")
	return zones, nil
}

// processHighlightFlag parses and validates the highlight flag if provided.
func processHighlightFlag(cmd *cobra.Command, zones timezoneDetails, highlight string, log *zerolog.Logger) (int, error) {
	if !cmd.Flags().Changed("highlight") {
		return -1, nil
	}

	log.Debug().Str("highlight", highlight).Msg("processing highlight flag")

	highlightHour, err := parseHighlightFlag(highlight, zones)
	if err != nil {
		return -1, err
	}

	log.Debug().Int("highlightHour", highlightHour).Msg("highlight column calculated")
	return highlightHour, nil
}

// localAlias is the Local alias: the name that stands for the local timezone.
const localAlias = "Local"

// localZone is the local timezone, identified by its resolved IANA name.
// The zero value is a local timezone whose name could not be resolved.
type localZone struct {
	name string
}

// isNamedBy reports whether the selected timezone name tz refers to the local
// timezone: the Local alias, or its resolved name when it has one.
func (l localZone) isNamedBy(tz string) bool {
	return tz == localAlias || (l.name != "" && tz == l.name)
}

// rowName returns the name to show for the displayed timezone tz: the
// resolved name in place of the Local alias, and tz otherwise. It only labels
// the row; the Local alias is still loaded as the local clock.
func (l localZone) rowName(tz string) string {
	if tz == localAlias && l.name != "" {
		return l.name
	}
	return tz
}

// wizardLabel returns the wizard's label for the Local alias entry:
// "Local (<resolved name>)", or "Local" when unresolved.
func (l localZone) wizardLabel() string {
	if l.name == "" {
		return localAlias
	}
	return fmt.Sprintf("%s (%s)", localAlias, l.name)
}

// localTimezone identifies the local timezone from TZ or the /etc/localtime symlink.
func localTimezone() localZone {
	return resolveLocalZone(os.LookupEnv, "/etc/localtime")
}

// resolveLocalZone identifies the local timezone by its IANA name. When TZ is
// set (read with lookupEnv), only TZ is used: one leading ':' is stripped, an
// empty value is UTC, an absolute path is resolved by its zoneinfo path, and
// any other value is its own name if it loads as a timezone. When TZ is unset,
// localtime must be a symlink, resolved by its zoneinfo path.
func resolveLocalZone(lookupEnv func(string) (string, bool), localtime string) localZone {
	tz, ok := lookupEnv("TZ")
	if !ok {
		info, err := os.Lstat(localtime)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			return localZone{}
		}
		return localZone{name: zoneinfoPathName(localtime)}
	}

	tz = strings.TrimPrefix(tz, ":")
	switch {
	case tz == "":
		return localZone{name: "UTC"}
	case filepath.IsAbs(tz):
		return localZone{name: zoneinfoPathName(tz)}
	default:
		return localZone{name: loadableName(tz)}
	}
}

// zoneinfoPathName returns the timezone name that path's zoneinfo path gives,
// or "" if none does. A symlink is named by its own target first, so a link
// to an alias such as zoneinfo/UTC keeps that name rather than the timezone
// the alias links on to; only if that target names no timezone is the link
// followed to its final target. Any other file is named by its own path.
func zoneinfoPathName(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return ""
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return zoneinfoName(path)
	}

	if target, err := os.Readlink(path); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		if name := zoneinfoName(filepath.Clean(target)); name != "" {
			return name
		}
	}

	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	return zoneinfoName(resolved)
}

// zoneinfoName returns the part of path after its last zoneinfo directory, if
// that loads as a timezone, or "" otherwise.
func zoneinfoName(path string) string {
	path = filepath.ToSlash(path)

	const segment = "/zoneinfo/"
	i := strings.LastIndex(path, segment)
	if i == -1 {
		return ""
	}
	return loadableName(path[i+len(segment):])
}

// loadableName returns name if it loads as a timezone other than the Local
// alias, or "" otherwise.
func loadableName(name string) string {
	if name == "" || name == localAlias {
		return ""
	}
	if _, err := time.LoadLocation(name); err != nil {
		return ""
	}
	return name
}
