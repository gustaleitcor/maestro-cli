package cmd

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"maestro-cli/internal/maestroapi"
)

var (
	exportSince string
	exportUntil string
	exportAll   bool
	exportOut   string
	exportSteps bool
)

var exportCmd = &cobra.Command{
	Use:   "export",
	Short: "Write what happened to your lines over a period, as CSV",
	Long: `Writes a row for each line of the runs queued over a period: its run and
line, whose it is, its cores and memory, the machine it ran on, its status,
the scheduler settings it was assigned under, when it was submitted,
assigned, started and finished, the group its user was in when it was
assigned, and its task. Lines with the same task ran the same build with the
same arguments, cores and memory. An administrator can measure it with orq's ` + "`sim evaluate`" + `,
as for a simulation: waits, slowdowns, utilization, fairness and the
objective Z.

Administrators can export everyone's lines with --all.

With --steps, an administrator exports instead the scheduler's steps that
had lines waiting, which the server keeps 30 days: when each ran, how many
lines were queued and assigned, how many machines there were, how many lines
it moved, and how long it took, in microseconds, to decide and in all.
orq's ` + "`sim steps`" + ` sums them up.`,
	Example: `  maestro export --since 2026-11-01 --until 2026-11-08 > lines.csv
  maestro export --since 2026-11-01 --all -o lines.csv
  maestro export --since 30d -o month.csv
  maestro export --steps --since 7d -o steps.csv`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		now := time.Now()
		since, until := relativeTime(exportSince, now), relativeTime(exportUntil, now)
		if since == "" {
			since = now.AddDate(0, 0, -7).Format(time.DateOnly)
		}
		if exportSteps && exportAll {
			return fmt.Errorf("--steps are everyone's already; leave out --all")
		}
		export := func(f *os.File) error {
			if exportSteps {
				return maestroapi.ExportSteps(cmd.Context(), maestroKey, since, until, f)
			}
			return maestroapi.ExportLines(cmd.Context(), maestroKey, since, until, exportAll, f)
		}
		if exportOut == "" || exportOut == "-" {
			return export(os.Stdout)
		}
		// A file is only left when the export worked.
		if err := save(exportOut, export); err != nil {
			return err
		}
		what := "the lines"
		if exportSteps {
			what = "the scheduler's steps"
		}
		fmt.Fprintf(os.Stderr, "%s %s into %s\n", successStyle.Render("Exported"), what, exportOut)
		return nil
	},
}

func init() {
	exportCmd.Flags().StringVar(&exportSince, "since", "", "start at this `time`: a day (2026-11-01), an RFC 3339 time, or an age such as 12h, 7d or 2w (default: a week ago)")
	exportCmd.Flags().StringVar(&exportUntil, "until", "", "end before this `time`, given the same ways (default: now)")
	exportCmd.Flags().BoolVar(&exportAll, "all", false, "everyone's lines (administrators only)")
	exportCmd.Flags().StringVarP(&exportOut, "output", "o", "", "the `file` to write (default: standard output)")
	exportCmd.Flags().BoolVar(&exportSteps, "steps", false, "the scheduler's steps and how long each took, in place of the lines (administrators only)")
	rootCmd.AddCommand(exportCmd)
}

// relativeTime turns 12h, 7d or 2w into the time that long before now, for
// --since and --until; anything else goes to the server as it is.
func relativeTime(s string, now time.Time) string {
	if len(s) < 2 {
		return s
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n < 0 {
		return s
	}
	var unit time.Duration
	switch s[len(s)-1] {
	case 'h':
		unit = time.Hour
	case 'd':
		unit = 24 * time.Hour
	case 'w':
		unit = 7 * 24 * time.Hour
	default:
		return s
	}
	return now.Add(-time.Duration(n) * unit).UTC().Format(time.RFC3339)
}
