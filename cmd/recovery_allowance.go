package cmd

import (
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"

	"github.com/drdreo/daylog/internal/athena"
	"github.com/drdreo/daylog/internal/capture"
	"github.com/drdreo/daylog/internal/config"
	"github.com/drdreo/daylog/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	c := &cobra.Command{Use: "recover-pi-685", Short: "Operate the frozen December 2026 Pi recovery allowance"}
	rootCmd.AddCommand(c)
	c.AddCommand(&cobra.Command{Use: "activate", Short: "Approve this exact manifest once (human only; no model call)", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := humanSource(""); err != nil {
			return fmt.Errorf("activation requires an independent human shell; no source override")
		}
		w, home, err := recoveryWorker()
		if err != nil {
			return err
		}
		f, err := os.Open(filepath.Join(home, ".local", "state", "daylog-one-time-allowance", "manifest.tsv"))
		if err != nil {
			return err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, 256*1024))
		if err != nil {
			return err
		}
		return w.ActivateRecovery(string(b))
	}}, &cobra.Command{Use: "step", Short: "Process at most one authorized receipt (starts with the pilot)", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		w, _, err := recoveryWorker()
		if err != nil {
			return err
		}
		progress, err := w.RecoveryStep(cmd.Context())
		if err != nil && progress == (athena.RecoveryProgress{}) {
			return err
		}
		if e := printJSON(cmd, progress); e != nil {
			return e
		}
		return err
	}})
}

// A cloned/scratch store must never receive this production exception, even
// when it contains the same candidate IDs. Normal workers remain portable.
func recoveryWorker() (*athena.Worker, string, error) {
	u, e := user.Current()
	if e != nil {
		return nil, "", e
	}
	root, e := store.DataDir()
	if e != nil {
		return nil, "", e
	}
	if runtime.GOOS != "darwin" || os.Getenv("DAYLOG_DIR") != "" || root != filepath.Join(u.HomeDir, "Library", "Application Support", "daylog") {
		return nil, "", fmt.Errorf("recovery is bound to the original default macOS store; no store override")
	}
	cfg, e := config.Load()
	if e != nil {
		return nil, "", e
	}
	if cfg.Mode != "live" || cfg.Runner.CallsPerDay != 40 {
		return nil, "", fmt.Errorf("original live mode and normal 40/day budget required")
	}
	q, e := capture.Open()
	if e != nil {
		return nil, "", e
	}
	return &athena.Worker{Queue: q, Config: cfg, Runner: athena.PiRunner{Config: cfg.Runner}}, u.HomeDir, nil
}
