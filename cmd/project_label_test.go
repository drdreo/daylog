package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitReportProjectLabel(t *testing.T) {
	home := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		out, err := runCLI(t, home, "agent:codex", args...)
		if err != nil {
			t.Fatal(args, out, err)
		}
		return out
	}
	run("add", "Unlabeled cli-chat report")
	run("add", "--project-label", "cli-chat-extra", "Unrelated report")
	args := []string{"add", "--project-label", "cli-chat", "--idempotency-key", "task-one", "Tested CLI cancellation"}
	ack := run(args...)
	if !strings.HasPrefix(ack, "queued ") || run(args...) != ack {
		t.Fatal(ack)
	}
	args[2] = "other"
	if out, err := runCLI(t, home, "agent:codex", args...); err == nil || !strings.Contains(out, "different content") {
		t.Fatal(out, err)
	}
	out := run("recall", "--project-label", "cli-chat")
	var result labelRecall
	if err := json.Unmarshal([]byte(out), &result); err != nil || result.ProjectLabel != "cli-chat" || result.ReportMatches != 1 || len(result.Reports) != 1 {
		t.Fatal(out, err)
	}
	r := result.Reports[0]
	if r.Candidate.ProjectLabel != "cli-chat" || r.Candidate.Source != "agent:codex" || r.Candidate.Origin != "report" || r.Candidate.Context.Cwd == "" || r.Candidate.ID != strings.TrimSpace(strings.TrimPrefix(ack, "queued ")) || r.Receipt.Status != "pending" {
		t.Fatal(out)
	}
	run("add", "--project-label", "cli-chat", "Follow-up report")
	out = run("recall", "--project-label", "cli-chat", "--limit", "1")
	if err := json.Unmarshal([]byte(out), &result); err != nil || result.ReportMatches != 2 || len(result.Reports) != 1 || result.Reports[0].Candidate.Text != "Follow-up report" {
		t.Fatal(out, err)
	}
}

func TestLabelRejectsInvalidInputsWithoutInitializing(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct {
		source string
		args   []string
	}{
		{"human:cli", []string{"add", "--project-label", "cli-chat", "Human note"}},
		{"agent:pi", []string{"add", "--project-label", "cli-chat", "--type", "todo", "A proposal"}},
		{"agent:pi", []string{"add", "--project-label=", "Report"}},
		{"agent:pi", []string{"add", "--project-label", "../other", "Report"}},
		{"agent:pi", []string{"add", "--project-label", "one", "--project-label", "two", "Report"}},
		{"agent:pi", []string{"recall", "--project-label", "cli-chat", "--project", recallRepo.Key()}},
		{"agent:pi", []string{"recall", "--project-label", "cli-chat"}}, // Missing store: no implicit initialization.
	} {
		if out, err := runCLI(t, home, tc.source, tc.args...); err == nil {
			t.Fatal(tc.args, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "data")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
