package athena

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/drdreo/daylog/internal/capture"
	"github.com/drdreo/daylog/internal/durable"
	"github.com/drdreo/daylog/internal/event"
)

// Release-bound authorization: there is deliberately no command to generate a
// grant, select a different cohort, reset this ledger, or supply a call limit.
const recoveryDigest = "4bd4156b911db96955121f988fad4c3778c8c3b14e944c35e20771eab067d8ee"
const recoveryPilot = "01M2TJNHQ9WV9YK1KGEQBAFD66"
const recoverySize = 685

type recoveryPin struct {
	id, at   string
	attempts int
}
type RecoveryProgress struct {
	Reserved, Processed, Skipped  int
	BlockedOn, LastID, LastStatus string
}
type recoveryLedger struct {
	Manifest string
	Progress RecoveryProgress
}

func (w *Worker) ledgerPath() string { return filepath.Join(w.Queue.Root, "pi-recovery-685.json") }
func pins(manifest, digest, pilot string, count int) ([]recoveryPin, error) {
	if capture.Hash([]byte(manifest)) != digest {
		return nil, fmt.Errorf("manifest does not match authorized snapshot")
	}
	rows := strings.Split(strings.TrimSuffix(manifest, "\n"), "\n")
	if len(rows) != count {
		return nil, fmt.Errorf("wrong cohort size")
	}
	all := make([]recoveryPin, 1, count)
	seen := map[string]bool{}
	for _, row := range rows {
		f := strings.Split(row, "\t")
		if len(f) != 3 || !capture.SafeID(f[0]) || seen[f[0]] {
			return nil, fmt.Errorf("invalid manifest row")
		}
		n, e := strconv.Atoi(f[2])
		if e != nil || n < 0 {
			return nil, fmt.Errorf("invalid attempts")
		}
		seen[f[0]] = true
		p := recoveryPin{f[0], f[1], n}
		if p.id == pilot {
			all[0] = p
		} else {
			all = append(all, p)
		}
	}
	if !seen[pilot] {
		return nil, fmt.Errorf("missing pilot")
	}
	return all, nil
}

// scope is checked under worker.lock. No glob or queue arrival can extend the grant.
func (w *Worker) recoveryScope(ps []recoveryPin) (map[string]capture.Item, error) {
	if w.Config.Mode != "live" {
		return nil, fmt.Errorf("live mode required")
	}
	items, e := w.Queue.List("")
	if e != nil {
		return nil, e
	}
	wanted := map[string]recoveryPin{}
	for _, p := range ps {
		wanted[p.id] = p
	}
	out := map[string]capture.Item{}
	for _, it := range items {
		c, r := it.Candidate, it.Receipt
		p, ok := wanted[c.ID]
		if !ok {
			if c.Source == "agent:pi" && r.AgentRetryBy == "agent:pi" && r.Status == "pending" {
				return nil, fmt.Errorf("pending recovery cohort expanded")
			}
			continue
		}
		if c.Source != "agent:pi" || c.Origin != "report" || c.Internal || r.AgentRetryBy != "agent:pi" {
			return nil, fmt.Errorf("%s: recovery ownership changed", p.id)
		}
		if r.Status != "processed" && !(r.Status == "pending" && r.UpdatedAt == p.at && r.Attempts == p.attempts && r.PlanID == "" && r.Disposition == "" && len(r.AppliedEvents) == 0) {
			return nil, fmt.Errorf("%s: recovery receipt changed (%s)", p.id, r.Status)
		}
		out[p.id] = it
	}
	if len(out) != len(ps) {
		return nil, fmt.Errorf("missing recovery receipts")
	}
	return out, nil
}
func (w *Worker) ActivateRecovery(manifest string) error {
	return w.activateRecovery(manifest, recoveryDigest, recoveryPilot, recoverySize)
}
func (w *Worker) activateRecovery(manifest, digest, pilot string, count int) error {
	ps, e := pins(manifest, digest, pilot, count)
	if e != nil {
		return e
	}
	unlock, e := durable.Lock(filepath.Join(w.Queue.Root, "worker.lock"), false)
	if e != nil {
		return e
	}
	defer unlock()
	if _, e = os.Lstat(w.ledgerPath()); !os.IsNotExist(e) {
		return fmt.Errorf("recovery already activated or ledger inaccessible")
	}
	items, e := w.recoveryScope(ps)
	if e != nil {
		return e
	}
	if items[ps[0].id].Receipt.Status != "pending" {
		return fmt.Errorf("pilot already handled; refusing activation")
	}
	return durable.JSON(w.ledgerPath(), recoveryLedger{Manifest: manifest})
}
func (w *Worker) RecoveryStep(ctx context.Context) (RecoveryProgress, error) {
	return w.recoveryStep(ctx, recoveryDigest, recoveryPilot, recoverySize)
}
func (w *Worker) recoveryStep(ctx context.Context, digest, pilot string, count int) (RecoveryProgress, error) {
	var l recoveryLedger
	s := &l.Progress
	unlock, e := durable.Lock(filepath.Join(w.Queue.Root, "worker.lock"), false)
	if e != nil {
		return *s, e
	}
	defer unlock()
	path := w.ledgerPath()
	if e = durable.Read(path, &l); e != nil {
		return *s, e
	}
	ps, e := pins(l.Manifest, digest, pilot, count)
	if e != nil {
		return *s, e
	}
	if s.BlockedOn != "" {
		return *s, fmt.Errorf("stopped at %s; no retry", s.BlockedOn)
	}
	if s.Reserved != s.Processed || s.Processed < 0 || s.Skipped < 0 || s.Processed > count || s.Skipped > count-s.Processed || (s.Processed == 0 && s.Skipped != 0) {
		return *s, fmt.Errorf("inconsistent recovery ledger")
	}
	i := s.Processed + s.Skipped
	if i > 0 && s.LastID != ps[i-1].id {
		return *s, fmt.Errorf("recovery cursor mismatch")
	}
	if i == len(ps) {
		return *s, nil
	}
	id := ps[i].id
	// Latch before any fallible operation. Even an ambiguous crash cannot
	// advance to another candidate or replay this one via the allowance.
	s.BlockedOn = id
	if e = durable.JSON(path, l); e != nil {
		return *s, e
	}
	items, e := w.recoveryScope(ps)
	if e != nil {
		return *s, e
	}
	for _, done := range ps[:i] {
		if items[done.id].Receipt.Status != "processed" {
			return *s, fmt.Errorf("previously handled %s no longer processed", done.id)
		}
	}
	it := items[id]
	if it.Receipt.Status == "processed" {
		if i == 0 {
			return *s, fmt.Errorf("pilot already handled")
		}
		s.Skipped++
		s.LastStatus = "already processed"
	} else {
		group := []capture.Item{it}
		in, e := w.input(group)
		if e != nil {
			return *s, e
		}
		if r, ok := w.Runner.(interface{ CheckExecutable() error }); ok {
			if e = r.CheckExecutable(); e != nil {
				return *s, e
			}
		}
		claim := event.NewID(w.now())
		r := &group[0].Receipt
		r.Status = "processing"
		r.Attempts++
		r.PlanID = claim
		r.UpdatedAt = w.now().Format(time.RFC3339Nano)
		if e = w.Queue.SaveReceipt(*r); e != nil {
			return *s, e
		}
		s.Reserved++
		if e = durable.JSON(path, l); e != nil {
			return *s, e
		}
		ctx, cancel := context.WithTimeout(ctx, time.Duration(w.Config.Runner.TimeoutSeconds)*time.Second)
		defer cancel()
		result, e := w.Runner.Run(ctx, in)
		if e == nil {
			e = Validate(in, result)
		}
		if e != nil {
			if f := w.fail(group, e); f != nil {
				return *s, fmt.Errorf("%v; saving failure: %w", e, f)
			}
			return *s, e
		}
		if e = w.commitOutput(in, result, claim, group, &Result{}); e != nil {
			return *s, e
		}
		var ack capture.Receipt
		if e = durable.Read(filepath.Join(w.Queue.Root, "receipts", id+".json"), &ack); e != nil {
			return *s, e
		}
		if ack.Status != "processed" || ack.PlanID != claim || ack.CandidateID != id {
			return *s, fmt.Errorf("processed acknowledgment missing")
		}
		s.Processed++
		s.LastStatus = "processed"
	}
	s.LastID = id
	s.BlockedOn = ""
	e = durable.JSON(path, l)
	return *s, e
}
