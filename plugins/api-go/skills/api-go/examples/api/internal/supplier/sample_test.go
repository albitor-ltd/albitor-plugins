package supplier

import (
	"errors"
	"testing"
	"time"
)

func TestFixtureDatesFollowNowAndAreMarkedSample(t *testing.T) {
	now := time.Date(2031, 6, 10, 15, 0, 0, 0, time.UTC)
	rec, err := LoadFixture([]byte(documentedResponse), now)
	if err != nil {
		t.Fatal(err)
	}
	// The expectation is computed from now, not a date the fixture holds.
	want := now.Truncate(24 * time.Hour).Add(14 * 24 * time.Hour).Format("2006-01-02")
	if rec.Due != want {
		t.Errorf("Due = %s, want %s (fixture is 14 days after its authored date)", rec.Due, want)
	}
	if !rec.Sample {
		t.Error("a fixture record is not marked Sample")
	}
}

func TestSampleRecordsAreNeverPersistable(t *testing.T) {
	rec, err := LoadFixture([]byte(documentedResponse), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := rec.Persistable(); !errors.Is(err, ErrSample) {
		t.Errorf("err = %v, want ErrSample", err)
	}
	if err := Real(Lookup{Reference: "R-1"}).Persistable(); err != nil {
		t.Errorf("a real record was refused: %v", err)
	}
}
