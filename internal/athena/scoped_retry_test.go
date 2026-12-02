package athena

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/drdreo/daylog/internal/capture"
	"github.com/drdreo/daylog/internal/durable"
)

func TestScopedRetryHonorsBudgetAndLeavesProcessedReportsAlone(t *testing.T) {
	w, f, c := fixture(t, "live")
	r := capture.Receipt{Version: Version, CandidateID: c.ID, AgentRetryBy: c.Source, Status: "pending", UpdatedAt: c.CapturedAt}
	if err := w.Queue.SaveReceipt(r); err != nil {
		t.Fatal(err)
	}
	other := c
	other.ID = ""
	other.Text = "Existing held report"
	other, err := w.Queue.Enqueue(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Queue.SaveReceipt(capture.Receipt{Version: Version, CandidateID: other.ID, Status: "processed", Disposition: "hold", UpdatedAt: c.CapturedAt}); err != nil {
		t.Fatal(err)
	}
	w.Config.Runner.CallsPerDay = 1
	budget := Budget{Version: Version, Date: w.now().Format("2006-01-02"), Calls: 1}
	path := filepath.Join(w.Queue.Root, "budget.json")
	if err := durable.JSON(path, budget); err != nil {
		t.Fatal(err)
	}
	once := func() error { _, err := w.Once(context.Background(), false); return err }
	if err := once(); err == nil || f.calls != 0 {
		t.Fatal(err, f.calls)
	}
	now := w.now().Add(24 * time.Hour)
	w.Now = func() time.Time { return now }
	f.fn = func(in Input) (Output, error) {
		if len(in.Candidates) != 1 || in.Candidates[0].ID != c.ID {
			t.Fatal(in.Candidates)
		}
		return Output{}, errors.New("synthetic failure")
	}
	if err := once(); err == nil || f.calls != 1 {
		t.Fatal(err, f.calls)
	}
	now = now.Add(24 * time.Hour)
	if err := once(); err != nil || f.calls != 1 {
		t.Fatal(err, f.calls)
	}
	var got Budget
	if err := durable.Read(path, &got); err != nil || got.Calls != 1 || got.Date == budget.Date {
		t.Fatal(got, err)
	}
}
