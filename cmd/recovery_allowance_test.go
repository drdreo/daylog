package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncidentActivationRejectsAgentBeforeStoreAccess(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	t.Setenv("DAYLOG_DIR", root)
	t.Setenv("DAYLOG_SOURCE", "agent:pi")
	cmd, _, err := rootCmd.Find([]string{"recover-pi-685", "activate"})
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.RunE(cmd, nil); err == nil || !strings.Contains(err.Error(), "independent human shell") {
		t.Fatal(err)
	}
	if cmd.Flags().Lookup("source") != nil {
		t.Fatal("source override accepted")
	}
	if _, _, err = recoveryWorker(); err == nil {
		t.Fatal("store override accepted")
	}
	if _, err = os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("scratch store touched", err)
	}
}
