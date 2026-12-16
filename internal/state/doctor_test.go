package state

import (
	"context"
	"github.com/coreaiutils/mcptray/internal/adapters"
	"testing"
)

type testDoctor struct {
	stubOactl
	report *adapters.DoctorReport
	err    error
}

func (d *testDoctor) Doctor(context.Context) (*adapters.DoctorReport, error) { return d.report, d.err }
func TestDoctorOutcomes(t *testing.T) {
	d := &testDoctor{report: &adapters.DoctorReport{OK: true, Checks: []adapters.DoctorCheck{{Name: "token", Status: "warn", Message: "missing"}}}}
	s := NewStore(d, &stubMcpgw{}, nil, nil, nil)
	check := func(msg string, n int) {
		t.Helper()
		s.RunDoctor(context.Background())
		snap := s.Snapshot()
		if snap.LastAction != msg || len(snap.DoctorIssues) != n {
			t.Fatal(snap.LastAction, snap.DoctorIssues)
		}
	}
	check("Doctor warnings", 1)
	d.report = nil
	d.err = context.DeadlineExceeded
	check("Doctor failed", 1)
	if s.Snapshot().OactlDoctor != nil {
		t.Fatal("stale report")
	}
	d.err = nil
	d.report = &adapters.DoctorReport{OK: true}
	check("Doctor passed", 0)
}
