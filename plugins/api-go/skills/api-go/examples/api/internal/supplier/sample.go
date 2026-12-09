package supplier

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// FixtureAuthored is the fixed anchor the shift is measured from; it is never shown to users.
// It is the date the fixture's calendar dates were written against. The loader shifts
// every date by the gap between this and now, so a sample record is never dated in a fixed year
// that later passes or lies years ahead. Never write a fixed future year into a fixture.
var FixtureAuthored = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// SampleBody is the supplier's documented example response, unchanged: exactly the documented
// fields and none other, taken from its published documentation when you build. It is what the
// client serves, marked Sample, under ALBITOR_LOCAL=1 with no credential.
const SampleBody = `{"reference":"R-100","status":"active","due":"2026-01-15"}`

// Record is the app's own wrapper for a supplier answer. Sample is the marker: it lives here, on
// the app's record, and never as a field added to Lookup (which stays the documented response).
type Record struct {
	Lookup
	Sample bool
}

// Real wraps an answer that came from the live supplier.
func Real(l Lookup) Record { return Record{Lookup: l} }

// LoadFixture decodes a fixture body (the documented response, unchanged on disk), shifts its dates
// relative to now and marks the result Sample.
func LoadFixture(body []byte, now time.Time) (Record, error) {
	var l Lookup
	if err := json.Unmarshal(body, &l); err != nil {
		return Record{}, fmt.Errorf("fixture: %w", err)
	}
	due, err := time.Parse("2006-01-02", l.Due)
	if err != nil {
		return Record{}, fmt.Errorf("fixture due: %w", err)
	}
	shift := now.UTC().Truncate(24 * time.Hour).Sub(FixtureAuthored)
	l.Due = due.Add(shift).Format("2006-01-02")
	return Record{Lookup: l, Sample: true}, nil
}

// ErrSample is returned when a sample record is offered for storage.
var ErrSample = errors.New("a sample record is never stored as a real one")

// Persistable is the one gate before a record is written: sample data is refused. Call it in the
// code that stores supplier records.
func (r Record) Persistable() error {
	if r.Sample {
		return ErrSample
	}
	return nil
}
