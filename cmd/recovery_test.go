package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/drdreo/daylog/internal/athena"
	"github.com/drdreo/daylog/internal/capture"
	"github.com/drdreo/daylog/internal/config"
	"github.com/drdreo/daylog/internal/durable"
)

func TestScopedSelectModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake Pi launcher")
	}
	home, _, cfg := diagnosticFixture(t)
	cfg.Runner.Binary = "/bin/sh"
	script := filepath.Join(home, "fake-pi")
	cfg.Runner.Arguments = []string{script}
	cfg.Runner.CallsPerDay = 7
	cfg.CaptureScopes = []config.Scope{{Harness: "pi", Directory: home, Projects: []string{home}}}
	err := os.WriteFile(script, []byte(`test "$1" = --offline && test "$8" = --list-models && test "$#" = 9 || exit 1
printf '%s\n' 'provider model context max-out thinking images' 'openai-codex newmodel 1K 1K yes no' 'other foreign 1K 1K no no'
`), 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	path, _ := config.Path()
	var original map[string]any
	if err := durable.Read(path, &original); err != nil {
		t.Fatal(err)
	}
	original["cloud_projects"] = []any{"legacy"}
	if err := durable.JSON(path, original); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"select-model", "new"}, {"select-model", "foreign"}, {"select-model", "NewModel"}, {"select-model", "newmodel", "--pi", script}, {"select-model", "--", "--help"}, {"setup", "--pi", script}} {
		if out, err := runCLI(t, home, "agent:pi", args...); err == nil {
			t.Fatal(args, out)
		}
	}
	var after map[string]any
	if err := durable.Read(path, &after); err != nil || !reflect.DeepEqual(original, after) {
		t.Fatal(after, err)
	}
	if out, err := runCLI(t, home, "agent:pi", "select-model", "newmodel"); err != nil {
		t.Fatal(out, err)
	}
	original["runner"].(map[string]any)["model"] = "newmodel"
	if err := durable.Read(path, &after); err != nil || !reflect.DeepEqual(original, after) {
		t.Fatal(after, err)
	}
}

func TestDoctorRejectsFuzzyCatalogMatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake Pi launcher")
	}
	home, _, cfg := diagnosticFixture(t)
	cfg.Runner.Binary = "/bin/sh"
	script := filepath.Join(home, "catalog-only")
	cfg.Runner.Arguments = []string{script}
	if err := os.WriteFile(script, []byte(`test "$8" = --list-models || exit 1
printf '%s\n' 'provider model context max-out thinking images' "other $9 1K 1K no no" "openai-codex $9-preview 1K 1K yes no"
`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, home, "agent:pi", "doctor", "--check-model")
	if err == nil || !strings.Contains(out, "not listed by configured Pi") {
		t.Fatal(out, err)
	}
}

func TestScopedRetry(t *testing.T) {
	home, q, cfg := diagnosticFixture(t)
	now := time.Now()
	c := diagnosticCandidate(t, q, now, "Synthetic failed report")
	r := capture.Receipt{Version: 2, CandidateID: c.ID, UpdatedAt: c.CapturedAt, Attempts: cfg.Runner.MaxAttempts, Reason: "provider failed"}
	save := func() {
		t.Helper()
		if err := q.SaveReceipt(r); err != nil {
			t.Fatal(err)
		}
	}
	run := func(source string, want bool, args ...string) {
		t.Helper()
		out, err := runCLI(t, home, source, append([]string{"queue", "retry-error", c.ID}, args...)...)
		if (err == nil) != want {
			t.Fatal(out, err)
		}
	}
	for _, status := range []string{"pending", "processing", "processed"} {
		r.Status = status
		save()
		run(c.Source, false)
	}
	r.Status = "error"
	save()
	run("agent:codex", false)
	run("human:cli", false)
	run("agent:codex", false, "--source", c.Source)
	r.Disposition = "hold"
	save()
	run(c.Source, false)
	r.Disposition = ""
	r.PlanID = "saved"
	save()
	run(c.Source, false)
	r.PlanID = ""
	save()
	planPath := filepath.Join(q.Root, "plans", "old.json")
	if err := durable.JSON(planPath, athena.Plan{Version: 2, Mode: "shadow", Status: "shadow", Input: athena.Input{Candidates: []capture.Candidate{c}}}); err != nil {
		t.Fatal(err)
	}
	run(c.Source, false)
	if err := os.Remove(planPath); err != nil {
		t.Fatal(err)
	}
	budgetPath := filepath.Join(q.Root, "budget.json")
	budget := athena.Budget{Version: 2, Date: now.Format("2006-01-02"), Calls: cfg.Runner.CallsPerDay}
	if err := durable.JSON(budgetPath, budget); err != nil {
		t.Fatal(err)
	}
	run(c.Source, true)
	run(c.Source, false)
	items, err := q.List("pending")
	if err != nil || len(items) != 1 || items[0].Receipt.AgentRetryBy != c.Source || items[0].Receipt.Attempts != r.Attempts {
		t.Fatal(items, err)
	}
	var got athena.Budget
	if err := durable.Read(budgetPath, &got); err != nil || got != budget {
		t.Fatal(got, err)
	}
	r = items[0].Receipt
	r.Status = "error"
	save()
	run(c.Source, false)
}
