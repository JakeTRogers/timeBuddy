## v2.0.12 (2026-12-14)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.9.3 to 6.9.4

## v2.0.11 (2026-12-12)

### Fix

- keep a config file that cannot be read
- stop reporting a missing config file on the first run
- add /v2 to the module path

### Refactor

- check and wrap errors the current way
- **agents**: drop the generic Go style file

## v2.0.10 (2026-12-11)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.9.2 to 6.9.3
- **deps**: bump github.com/charmbracelet/lipgloss from 1.1.0 to 1.1.1 (#134)
- **deps**: bump github.com/charmbracelet/bubbletea from 1.3.10 to 1.3.11 (#133)
- **deps**: bump github.com/charmbracelet/bubbles from 1.0.0 to 1.0.1 (#136)

## v2.0.9 (2026-11-28)

### Fix

- identify the local timezone by its resolved IANA name
- stop saving the local timezone as a selected timezone
- read UTC offset per hour column for labels and highlight

## v2.0.8 (2026-11-28)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.8.3 to 6.9.2
- **deps**: bump github.com/spf13/pflag from 1.0.10 to 1.1.0 (#126)

## v2.0.7 (2026-11-27)

### Refactor

- adopt modern Go idioms after the 1.27 upgrade

## v2.0.6 (2026-09-07)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.8.1 to 6.8.3

## v2.0.5 (2026-06-21)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.7.8 to 6.8.1
- **deps**: bump github.com/rs/zerolog from 1.34.0 to 1.35.1

## v2.0.4 (2026-03-22)

### Fix

- **deps**: bump github.com/charmbracelet/bubbles from 0.21.0 to 1.0.0

### Refactor

- **wizard**: replace b.WriteString(fmt.Sprintf()) with fmt.Fprintf for efficiency

## v2.0.3 (2026-01-16)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.7.7 to 6.7.8

## v2.0.2 (2025-12-29)

### Refactor

- eliminate global state in root & sub-commands to improve testability; enhance logging

## v2.0.1 (2025-12-28)

### Refactor

- refactor: rewrite to follow go.instructions.md

## v2.0.0 (2025-12-22)

### Feature

- **list**: update timezone list by adding America/Coyhaique and removing obsolete entries
- add live mode
- **wizard**: add interactive timezone selection wizard and related functionality

### Fix

- **logger**: refactor SetLogLevel function for improved readability
- improve timezone handling, config creation, and highlight parsing
- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.6.8 to 6.7.7
- **deps**: bump github.com/spf13/cobra from 1.10.1 to 1.10.2

## v1.2.6 (2025-10-05)

### Fix

- bump Go version from 1.23 to 1.25
- **deps**: bump github.com/spf13/viper from 1.20.1 to 1.21.0
- **deps**: bump github.com/spf13/cobra from 1.9.1 to 1.10.1
- **deps**: bump github.com/spf13/pflag from 1.0.7 to 1.0.10

## v1.2.5 (2025-08-17)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.6.7 to 6.6.8
- **deps**: bump github.com/spf13/pflag from 1.0.6 to 1.0.7

## v1.2.4 (2025-07-13)

### Fix

- **actions**: add permissions section to lint and version bump check workflows
- **deps**: bump github.com/go-viper/mapstructure/v2 from 2.2.1 to 2.3.0

## v1.2.3 (2025-05-31)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.6.6 to 6.6.7

## v1.2.2 (2025-05-31)

### Fix

- **deps**: bump github.com/rs/zerolog from 1.33.0 to 1.34.0

## v1.2.1 (2025-05-31)

### Fix

- **deps**: bump github.com/spf13/viper from 1.19.0 to 1.20.1

## v1.2.0 (2025-03-01)

### Feature

- add user-selectable time highlight for --date option

## v1.1.12 (2025-02-23)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.5.9 to 6.6.6

## v1.1.11 (2025-02-23)

### Fix

- **deps**: bump github.com/spf13/cobra from 1.8.0 to 1.9.1

## v1.1.10 (2025-02-23)

### Fix

- **deps**: bump github.com/spf13/viper from 1.18.2 to 1.19.0

## v1.1.9 (2024-05-27)

### Fix

- **deps**: bump github.com/rs/zerolog from 1.32.0 to 1.33.0

## v1.1.8 (2024-05-14)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.5.8 to 6.5.9

## v1.1.7 (2024-05-05)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.5.4 to 6.5.8

## v1.1.6 (2024-02-05)

### Fix

- **deps**: bump github.com/rs/zerolog from 1.31.0 to 1.32.0

## v1.1.5 (2024-02-03)

### Fix

- **deps**: bump github.com/jedib0t/go-pretty/v6 from 6.5.3 to 6.5.4

## v1.1.4 (2024-01-21)

### Fix

- **deps**: Bump github.com/jedib0t/go-pretty/v6 from 6.5.2 to 6.5.3

## v1.1.3 (2024-01-12)

## v1.1.2 (2024-01-12)

## v1.1.1 (2024-01-09)

## v1.0.1 (2024-01-09)

## v1.0.0 (2024-01-02)
