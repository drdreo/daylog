package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/drdreo/daylog/internal/athena"
	"github.com/drdreo/daylog/internal/capture"
	"github.com/drdreo/daylog/internal/config"
	"github.com/drdreo/daylog/internal/durable"
	"github.com/drdreo/daylog/internal/event"
	"github.com/spf13/cobra"
)

// Neither recovery command accepts a source override or setup options.
func recoveryAgent() (string, error) {
	s, err := resolveSource("")
	if err != nil {
		return "", err
	}
	if event.Human(s) {
		return "", fmt.Errorf("requires the calling agent's DAYLOG_SOURCE")
	}
	return s, nil
}

func registerRecovery(queue *cobra.Command) {
	rootCmd.AddCommand(&cobra.Command{Use: "select-model MODEL", Short: "Select an exact listed model for the configured provider (agent recovery)", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := recoveryAgent(); err != nil {
			return err
		}
		return config.SelectModel(args[0], func(r config.Runner) error { return athena.CheckModel(cmd.Context(), r, args[0]) })
	}})
	queue.AddCommand(&cobra.Command{Use: "retry-error CANDIDATE", Short: "Queue one fresh attempt for the calling agent's failed, unplanned report", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		source, err := recoveryAgent()
		if err != nil {
			return err
		}
		return retryError(source, args[0])
	}})
}

func retryError(source, id string) error {
	q, err := capture.Open()
	if err != nil {
		return err
	}
	unlock, err := durable.Lock(filepath.Join(q.Root, "worker.lock"), false)
	if err != nil {
		return err
	}
	defer unlock()
	items, err := q.List("error")
	if err != nil {
		return err
	}
	for _, it := range items {
		if it.Candidate.ID != id {
			continue
		}
		r := it.Receipt
		if it.Candidate.Source != source || r.AgentRetryBy != "" || r.PlanID != "" || r.Disposition != "" || len(r.AppliedEvents) != 0 {
			return fmt.Errorf("report not eligible for scoped retry")
		}
		// A receipt can lose its plan pointer when an episode is re-evaluated.
		dir := filepath.Join(q.Root, "plans")
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			var p athena.Plan
			if err := durable.Read(filepath.Join(dir, f.Name()), &p); err != nil {
				return err
			}
			if p.Version != athena.Version {
				return fmt.Errorf("unsupported saved plan")
			}
			for _, c := range p.Input.Candidates {
				if c.ID == id {
					return fmt.Errorf("report has a saved plan")
				}
			}
		}
		r.Status = "pending"
		r.AgentRetryBy = source
		r.NextAttemptAt = ""
		r.UpdatedAt = time.Now().Format(time.RFC3339Nano)
		return q.SaveReceipt(r)
	}
	return fmt.Errorf("no matching failed report")
}
