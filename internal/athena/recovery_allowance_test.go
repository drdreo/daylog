package athena

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/drdreo/daylog/internal/capture"
	"github.com/drdreo/daylog/internal/durable"
)

type recoveryFixture struct {
	w                *Worker
	f                *fakeRunner
	ids              []string
	manifest, digest string
}

func cohort(t *testing.T) *recoveryFixture {
	t.Helper()
	w, f, c := fixture(t, "live")
	x := &recoveryFixture{w: w, f: f}
	for i := 0; i < 3; i++ {
		c.ID = ""
		c.Source = "agent:pi"
		r, e := w.Queue.Enqueue(c)
		if e != nil {
			t.Fatal(e)
		}
		x.ids = append(x.ids, r.ID)
		x.manifest += fmt.Sprintf("%s\t%s\t3\n", r.ID, c.CapturedAt)
		if e = w.Queue.SaveReceipt(capture.Receipt{Version: Version, CandidateID: r.ID, AgentRetryBy: c.Source, Status: "pending", Attempts: 3, UpdatedAt: c.CapturedAt}); e != nil {
			t.Fatal(e)
		}
	}
	x.digest = capture.Hash([]byte(x.manifest))
	return x
}
func (x *recoveryFixture) activate() error {
	return x.w.activateRecovery(x.manifest, x.digest, x.ids[1], 3)
}
func (x *recoveryFixture) step() (RecoveryProgress, error) {
	return x.w.recoveryStep(context.Background(), x.digest, x.ids[1], 3)
}
func TestRecoveryOnce(t *testing.T) {
	x := cohort(t)
	if _, e := x.step(); e == nil {
		t.Fatal("self activated")
	}
	if x.w.ActivateRecovery(x.manifest) == nil {
		t.Fatal("accepted unpinned manifest")
	}
	if e := x.activate(); e != nil {
		t.Fatal(e)
	}
	if x.activate() == nil {
		t.Fatal("reactivated")
	}
	b := Budget{Version: Version, Calls: 40, Date: x.w.now().Format("2006-01-02")}
	path := filepath.Join(x.w.Queue.Root, "budget.json")
	if e := durable.JSON(path, b); e != nil {
		t.Fatal(e)
	}
	for j, id := range []string{x.ids[1], x.ids[0], x.ids[2]} {
		state, e := x.step()
		if e != nil || state.Processed != j+1 || state.LastID != id || state.BlockedOn != "" {
			t.Fatal(state, e)
		}
	}
	if _, e := x.step(); e != nil || x.f.calls != 3 {
		t.Fatal(e, x.f.calls)
	}
	var got Budget
	if e := durable.Read(path, &got); e != nil || got != b {
		t.Fatal(e, got)
	}
	pending, e := x.w.Queue.List("pending")
	if e != nil || len(pending) != 1 || pending[0].Candidate.Source != "agent:claude" {
		t.Fatal(e, len(pending))
	}
}
func TestRecoveryStopOnErrorAndCrash(t *testing.T) {
	for _, fault := range []string{"pilot", "later", "crash", "scope", "shadow"} {
		t.Run(fault, func(t *testing.T) {
			x := cohort(t)
			if e := x.activate(); e != nil {
				t.Fatal(e)
			}
			if fault == "later" {
				if _, e := x.step(); e != nil {
					t.Fatal(e)
				}
			}
			switch fault {
			case "pilot", "later":
				x.f.fn = func(Input) (Output, error) { return Output{}, errors.New("runner failure") }
			case "crash":
				x.w.AfterAppend = func() error { return errors.New("crash before ack") }
			case "scope":
				items, _ := x.w.Queue.List("")
				for _, it := range items {
					if it.Candidate.ID == x.ids[2] {
						r := it.Receipt
						r.Attempts++
						if e := x.w.Queue.SaveReceipt(r); e != nil {
							t.Fatal(e)
						}
					}
				}
			case "shadow":
				x.w.Config.Mode = "shadow"
			}
			s, e := x.step()
			if e == nil || s.BlockedOn == "" {
				t.Fatal(s, e)
			}
			calls := x.f.calls
			restart := *x.w
			x.w = &restart
			if _, e := x.step(); e == nil || x.f.calls != calls || x.activate() == nil {
				t.Fatal("retried after error", e)
			}
			if (fault == "scope" || fault == "shadow") && calls != 0 {
				t.Fatal(calls)
			}
		})
	}
}
func TestRecoveryConcurrentAndSkip(t *testing.T) {
	x := cohort(t)
	if e := x.activate(); e != nil {
		t.Fatal(e)
	}
	entered, release := make(chan bool), make(chan bool)
	orig := x.f.fn
	x.f.fn = func(in Input) (Output, error) { close(entered); <-release; return orig(in) }
	done := make(chan error, 1)
	go func() { _, e := x.step(); done <- e }()
	<-entered
	if _, e := x.step(); e == nil {
		t.Fatal("duplicate lock succeeded")
	}
	if _, e := x.w.Once(context.Background(), false); e == nil {
		t.Fatal("regular worker not excluded")
	}
	close(release)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	items, e := x.w.Queue.List("")
	if e != nil {
		t.Fatal(e)
	}
	for _, it := range items {
		if it.Candidate.ID == x.ids[0] {
			r := it.Receipt
			r.Status = "processed"
			if e = x.w.Queue.SaveReceipt(r); e != nil {
				t.Fatal(e)
			}
		}
	}
	s, e := x.step()
	if e != nil || s.Skipped != 1 || s.Reserved != 1 || x.f.calls != 1 {
		t.Fatal(s, e)
	}
}
