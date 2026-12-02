package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// fixturesDir is the repository's shared test data (the same files the JavaScript tests use).
var fixturesDir = filepath.Join("..", "..", "..", "tests", "fixtures")

// readJSON loads a fixture file into v.
func readJSON(t testing.TB, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

// testParams is the default scenario that tests override field by field.
func testParams() UserParams {
	return UserParams{Model: SEIR, R0: 2.5, IncubationDays: 5, InfectiousDays: 7, Population: 1e6, InitialInfected: 10, VaccineEfficacy: 0, HorizonDays: 300}
}

// options builds integrator options from user-facing parameters and interventions.
func options(t testing.TB, p UserParams, ivs []Intervention) IntegrateOptions {
	t.Helper()
	rates, err := UserToInternal(p)
	if err != nil {
		t.Fatalf("UserToInternal: %v", err)
	}
	return IntegrateOptions{
		Model: p.Model, Rates: rates, Population: p.Population, InitialInfected: p.InitialInfected,
		VaccineEfficacy: p.VaccineEfficacy, Schedule: BuildSchedule(ivs, p.HorizonDays), HorizonDays: p.HorizonDays,
	}
}

// run solves a scenario with the default daily grid.
func run(t testing.TB, p UserParams, ivs []Intervention) Trajectory {
	t.Helper()
	traj, _, err := Integrate(options(t, p, ivs))
	if err != nil {
		t.Fatalf("Integrate: %v", err)
	}
	return traj
}

// near fails the test unless |a-b| <= tol.
func near(t testing.TB, name string, a, b, tol float64) {
	t.Helper()
	d := a - b
	if d < 0 {
		d = -d
	}
	if !(d <= tol) {
		t.Errorf("%s: got %.17g, want %.17g (tolerance %g)", name, a, b, tol)
	}
}
