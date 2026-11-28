package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"maestro-cli/internal/maestroapi"
)

var settingsAsJSON bool

var settingsCmd = &cobra.Command{
	Use:   "settings",
	Short: "Show the server's settings: the limits on each user and how lines are scheduled",
	Long: `Shows how many images each user may keep, how many cores each user's
lines may hold and how long runs are kept, and how the scheduler chooses whose line goes next and where: the policy of each of the three queues,
the score's weights and how a user's share of the machines is measured.
Then the other limits: how often the runner looks at the machines and how
long it waits on them, what a generator and a line may take, how long a
build, a session and a key last. An administrator changes them on the
Maestro page.`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		settings, err := maestroapi.GetSettings(cmd.Context(), maestroKey)
		if err != nil {
			return err
		}
		if settingsAsJSON {
			return writeJSON(os.Stdout, settings)
		}
		return writeSettings(os.Stdout, settings)
	},
}

func init() {
	settingsCmd.Flags().BoolVar(&settingsAsJSON, "json", false, "print the settings as JSON")
	rootCmd.AddCommand(settingsCmd)
}

func writeSettings(out io.Writer, s *maestroapi.Settings) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "images per user\t%d\n", s.ImagesPerUser)
	cores := "no ceiling"
	if s.UserMaxCPUs > 0 {
		cores = fmt.Sprint(s.UserMaxCPUs)
	}
	fmt.Fprintf(w, "cores per user\t%s\n", cores)
	kept := "until someone deletes them"
	if s.RunRetentionDays > 0 {
		kept = fmt.Sprintf("%d days after their last line ends", s.RunRetentionDays)
	}
	fmt.Fprintf(w, "runs kept\t%s\n", kept)
	if c := s.Scheduler; c != nil {
		var weights []string
		for _, u := range c.Weights {
			weights = append(weights, fmt.Sprintf("user %d: %g cpu, %g memory", u.User, u.CPUs, u.Memory))
		}
		if len(weights) == 0 {
			weights = []string{"everyone 1"}
		}
		policies := [][2]string{
			{"a user's head", c.User},
			{"among a group's heads", c.Dispatcher},
			{"on a machine", c.Machine},
		}
		if c.Dispatcher == "" && c.Select != "" {
			// A server from before the three queues has four policies and
			// a limit on staged lines, and is shown as it answers.
			staged := fmt.Sprint(c.StagedCapacity)
			if c.StagedCapacity == 0 {
				staged = "twice the machines"
			}
			policies = [][2]string{
				{"within a user", c.User},
				{"among users", c.Select},
				{"staged lines, in turn between groups", c.Allocate},
				{"on a machine", c.Machine},
				{"staged at most", staged + ", per group"},
			}
		}
		for _, row := range append(policies, [][2]string{
			{"waiting on a machine", fmt.Sprint(c.Depth)},
			{"score weights", fmt.Sprintf("cpu %g · memory %g · waiting %g · share %g", c.CPUWeight, c.MemoryWeight, c.AgingWeight, c.ShareWeight)},
			{"waiting horizon", fmt.Sprintf("%g min", c.HorizonMinutes)},
			{"share measure", c.Share},
			{"half-life", fmt.Sprintf("%g h", c.HalfLifeHours)},
			{"window", window(c.WindowHours)},
			{"seed (siro, machine draw)", fmt.Sprint(c.Seed)},
			{"user weights", strings.Join(weights, "; ")},
		}...) {
			fmt.Fprintf(w, "%s\t%s\n", row[0], row[1])
		}
	}
	for _, l := range s.LimitList {
		v, ok := s.Limits[l.Key]
		if !ok {
			v = l.Default
		}
		fmt.Fprintf(w, "%s\t%d %s\n", strings.ReplaceAll(l.Key, "_", " "), v, l.Unit)
	}
	return w.Flush()
}

// window is the sliding window's length, or - from a server without one.
func window(hours float64) string {
	if hours == 0 {
		return "-"
	}
	return fmt.Sprintf("%g h", hours)
}
