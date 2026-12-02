package sim

import (
	"math"
	"net/url"
	"strings"
	"testing"
)

func TestUnitConversionLayer(t *testing.T) {
	r, err := UserToInternal(UserParams{Model: SEIR, R0: 3, IncubationDays: 4, InfectiousDays: 5, Population: 1000, InitialInfected: 1, HorizonDays: 100})
	if err != nil {
		t.Fatal(err)
	}
	near(t, "gamma", r.GammaPerDay, 0.2, 1e-15)
	near(t, "sigma", r.SigmaPerDay, 0.25, 1e-15)
	near(t, "beta = R0 gamma", r.BetaPerDay, 0.6, 1e-15)
	r0, inc, inf, hasInc := InternalToUser(r)
	near(t, "round trip R0", r0, 3, 1e-14)
	near(t, "round trip incubation", inc, 4, 1e-14)
	near(t, "round trip infectious", inf, 5, 1e-14)
	if !hasInc {
		t.Error("SEIR has an incubation period")
	}
	sir, err := UserToInternal(UserParams{Model: SIR, R0: 2, IncubationDays: -999, InfectiousDays: 5, Population: 1000, InitialInfected: 1, HorizonDays: 100})
	if err != nil {
		t.Fatalf("SIR must ignore the incubation field: %v", err)
	}
	if sir.HasSigma {
		t.Error("SIR has no sigma")
	}
}

func TestInputValidation(t *testing.T) {
	if issues := ValidateUserParams(testParams()); len(issues) != 0 {
		t.Fatalf("defaults must be valid: %v", issues)
	}
	for _, r0 := range []float64{0, 1} {
		p := testParams()
		p.R0 = r0
		if issues := ValidateUserParams(p); len(issues) != 0 {
			t.Errorf("R0 = %g must be valid: %v", r0, issues)
		}
	}
	bad := []struct {
		field string
		edit  func(*UserParams)
	}{
		{"r0", func(p *UserParams) { p.R0 = math.NaN() }},
		{"r0", func(p *UserParams) { p.R0 = -1 }},
		{"r0", func(p *UserParams) { p.R0 = 51 }},
		{"infectiousDays", func(p *UserParams) { p.InfectiousDays = 0 }},
		{"incubationDays", func(p *UserParams) { p.IncubationDays = math.Inf(1) }},
		{"population", func(p *UserParams) { p.Population = 0 }},
		{"population", func(p *UserParams) { p.Population = 1e11 }},
		{"horizonDays", func(p *UserParams) { p.HorizonDays = 5000 }},
		{"vaccineEfficacy", func(p *UserParams) { p.VaccineEfficacy = 1.5 }},
		{"initialInfected", func(p *UserParams) { p.InitialInfected = 0 }},
		{"initialInfected", func(p *UserParams) { p.InitialInfected = math.NaN() }},
		{"initialInfected", func(p *UserParams) { p.InitialInfected = 2e6 }},
	}
	for i, b := range bad {
		p := testParams()
		b.edit(&p)
		issues := ValidateUserParams(p)
		found := false
		for _, is := range issues {
			found = found || is.Field == b.field
		}
		if !found {
			t.Errorf("case %d: expected an issue on %s, got %v", i, b.field, issues)
		}
	}
	stiff := testParams()
	stiff.R0, stiff.InfectiousDays = 50, 0.1
	issues := ValidateUserParams(stiff)
	if len(issues) != 1 || issues[0].Code != CodeTooStiff {
		t.Errorf("extremely stiff combination must be refused: %v", issues)
	}
	if _, err := UserToInternal(stiff); err == nil {
		t.Error("UserToInternal must return the typed error")
	} else if _, ok := err.(*ParamError); !ok {
		t.Errorf("want *ParamError, got %T", err)
	}
}

func TestBuildSchedule(t *testing.T) {
	one := BuildSchedule(nil, 100)
	if len(one) != 1 || one[0].ContactMultiplier != 1 || one[0].VaccinationRatePerDay != 0 || one[0].EndDay != 100 {
		t.Errorf("no events must give one neutral segment: %+v", one)
	}
	ivs := []Intervention{{Type: ContactReduction, StartDay: 10, EndDay: 50, Strength: 0.5}}
	s := BuildSchedule(ivs, 100)
	if len(s) != 3 || s[1].StartDay != 10 || s[1].EndDay != 50 || s[1].ContactMultiplier != 0.5 {
		t.Errorf("split at event boundaries: %+v", s)
	}
	both := []Intervention{
		{Type: ContactReduction, StartDay: 10, EndDay: 50, Strength: 0.5},
		{Type: ContactReduction, StartDay: 30, EndDay: 70, Strength: 0.2},
		{Type: Vaccination, StartDay: 20, EndDay: 60, Strength: 0.01},
		{Type: Vaccination, StartDay: 40, EndDay: 80, Strength: 0.02},
	}
	s = BuildSchedule(both, 100)
	for _, seg := range s {
		if seg.StartDay == 40 {
			near(t, "contact reductions multiply", seg.ContactMultiplier, 0.5*0.8, 1e-15)
			near(t, "vaccination rates add", seg.VaccinationRatePerDay, 0.03, 1e-15)
		}
	}
	// Half-open [start, end), and events running past the horizon are clipped.
	s = BuildSchedule([]Intervention{{Type: ContactReduction, StartDay: 10, EndDay: 500, Strength: 0.5}}, 100)
	if len(s) != 2 || s[1].EndDay != 100 || ContactMultiplierAt(s, 10) != 0.5 || ContactMultiplierAt(s, 9.999) != 1 || ContactMultiplierAt(s, 100) != 0.5 {
		t.Errorf("half-open intervals and clipping: %+v", s)
	}
}

func TestValidateInterventions(t *testing.T) {
	good := []Intervention{{Type: ContactReduction, StartDay: 10, EndDay: 50, Strength: 0.3}}
	if v := ValidateInterventions(good, SEIR, 100); len(v) != 0 {
		t.Errorf("sensible events must pass: %v", v)
	}
	bads := []Intervention{
		{Type: ContactReduction, StartDay: -1, EndDay: 5, Strength: 0.3},
		{Type: ContactReduction, StartDay: 10, EndDay: 10, Strength: 0.3},
		{Type: ContactReduction, StartDay: 10, EndDay: 20, Strength: 1.2},
		{Type: ContactReduction, StartDay: 200, EndDay: 300, Strength: 0.3},
		{Type: ContactReduction, StartDay: math.NaN(), EndDay: 20, Strength: 0.3},
	}
	for i, b := range bads {
		if v := ValidateInterventions([]Intervention{b}, SEIR, 100); len(v) == 0 {
			t.Errorf("bad event %d must be rejected", i)
		}
	}
	vax := []Intervention{{Type: Vaccination, StartDay: 5, EndDay: 20, Strength: 0.01}}
	if v := ValidateInterventions(vax, SEIR, 100); len(v) != 1 || v[0].Code != CodeUnsupportedForModel {
		t.Errorf("vaccination needs SEIRV: %v", v)
	}
	stiff := []Intervention{{Type: Vaccination, StartDay: 5, EndDay: 50, Strength: 1}, {Type: Vaccination, StartDay: 5, EndDay: 50, Strength: 1}}
	var heavy []Intervention
	for i := 0; i < 25; i++ {
		heavy = append(heavy, stiff[0])
	}
	if v := ValidateInterventions(heavy, SEIRV, 100); len(v) == 0 || v[0].Code != CodeTooStiff {
		t.Errorf("summed vaccination rates above the limit must be refused: %v", v)
	}
}

func TestDerivedQuantities(t *testing.T) {
	for _, c := range [][2]float64{{2, 0.5}, {4, 0.75}, {1, 0}, {0.5, 0}} {
		got, err := HerdImmunityThreshold(c[0])
		if err != nil || got != c[1] {
			t.Errorf("herd immunity for R0 %g: %g, %v", c[0], got, err)
		}
	}
	if _, err := HerdImmunityThreshold(math.NaN()); err == nil {
		t.Error("NaN must be rejected")
	}
	if _, err := HerdImmunityThreshold(-1); err == nil {
		t.Error("negative R0 must be rejected")
	}
	z, _ := FinalSizeFraction(2)
	near(t, "final size R0=2", z, 0.79681213, 1e-8)
	for _, r0 := range []float64{1.0001, 1.2, 2, 3, 10, 50} {
		z, _ := FinalSizeFraction(r0)
		near(t, "residual", z, 1-math.Exp(-r0*z), 1e-13)
		if z <= 0 || z > 1 {
			t.Errorf("final size %g for R0 %g out of range", z, r0)
		}
	}
	z, _ = FinalSizeFraction(1.001)
	near(t, "near-critical final size", z, 2*0.001, 1e-3)
	for _, r0 := range []float64{1, 0.3, 0} {
		if z, _ := FinalSizeFraction(r0); z != 0 {
			t.Errorf("R0 = %g has no outbreak root", r0)
		}
	}
	near(t, "SIR growth", EarlyGrowthRate(SIR, InternalParams{BetaPerDay: 0.4, GammaPerDay: 0.2}), 0.2, 1e-15)
	near(t, "SEIR growth exactly 1", EarlyGrowthRate(SEIR, InternalParams{BetaPerDay: 4, GammaPerDay: 1, SigmaPerDay: 1, HasSigma: true}), 1, 1e-14)
	near(t, "SEIR growth closed form", EarlyGrowthRate(SEIR, InternalParams{BetaPerDay: 0.5, GammaPerDay: 0.25, SigmaPerDay: 0.25, HasSigma: true}), (-0.5+math.Sqrt(0.5))/2, 1e-14)
	near(t, "R0 = 1 gives r = 0", EarlyGrowthRate(SEIR, InternalParams{BetaPerDay: 0.3, GammaPerDay: 0.3, SigmaPerDay: 0.7, HasSigma: true}), 0, 1e-14)
	near(t, "sigma to infinity recovers SIR", EarlyGrowthRate(SEIR, InternalParams{BetaPerDay: 0.6, GammaPerDay: 0.2, SigmaPerDay: 1e8, HasSigma: true}), 0.4, 1e-6)
	if d, ok := DoublingTime(0.2); !ok || math.Abs(d-math.Ln2/0.2) > 1e-15 {
		t.Error("doubling time")
	}
	if _, ok := DoublingTime(-0.1); ok {
		t.Error("no doubling time for a shrinking epidemic")
	}
	if d, ok := HalvingTime(-0.1); !ok || math.Abs(d-math.Ln2/0.1) > 1e-15 {
		t.Error("halving time")
	}
}

func TestPeakRefinementAndHelpers(t *testing.T) {
	times := []float64{0, 1, 2, 3, 4, 5, 6}
	vals := make([]float64, len(times))
	for i, x := range times {
		vals[i] = 10 - (x-3.3)*(x-3.3)
	}
	p := PeakOf(times, vals)
	near(t, "peak day", p.Day, 3.3, 1e-12)
	near(t, "peak value", p.Value, 10, 1e-12)
	edge := PeakOf([]float64{0, 1, 2}, []float64{5, 3, 1})
	if edge.Day != 0 || edge.Value != 5 {
		t.Errorf("peak at the edge falls back to the grid maximum: %+v", edge)
	}
	flat := PeakOf([]float64{0, 1, 2, 3}, []float64{1, 2, 2, 1})
	if flat.Value < 2 {
		t.Errorf("flat top: %+v", flat)
	}
	// Exact exponential: log-slope recovers the rate.
	ts := []float64{0, 1, 2, 3, 4, 5}
	vs := make([]float64, len(ts))
	for i, x := range ts {
		vs[i] = 3 * math.Exp(0.37*x)
	}
	slope, err := LogSlope(ts, vs, 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "log slope", slope, 0.37, 1e-12)
	if _, err := LogSlope(ts, vs, 0, 0.5); err == nil {
		t.Error("too few points must be rejected")
	}
	// R_eff on hand-computed points: R0 * c * (S + (1-e) V) / N.
	traj := Trajectory{Times: []float64{0, 10}, S: []float64{900, 500}, V: []float64{0, 200}}
	sched := []ScheduleSegment{{StartDay: 0, EndDay: 5, ContactMultiplier: 1}, {StartDay: 5, EndDay: 20, ContactMultiplier: 0.5}}
	reff := EffectiveR(&traj, 3, 1000, 0.8, sched)
	near(t, "R_eff day 0", reff[0], 3*1*900.0/1000, 1e-15)
	near(t, "R_eff day 10", reff[1], 3*0.5*(500+0.2*200)/1000, 1e-15)
	inc := IncidencePerDay(&Trajectory{Times: []float64{0, 2, 3}, CumInfections: []float64{10, 30, 35}})
	if len(inc) != 2 || inc[0] != 10 || inc[1] != 5 {
		t.Errorf("incidence per day: %v", inc)
	}
}

func TestRunScenario(t *testing.T) {
	s := Scenario{Params: testParams(), Interventions: []Intervention{{Type: ContactReduction, StartDay: 30, EndDay: 120, Strength: 0.4}}, Seed: 12345, EnsembleSize: 100}
	s.Params.HorizonDays = 365
	out, err := RunScenario(s)
	if err != nil || out.Result == nil {
		t.Fatalf("scenario must solve: %v %+v", err, out.Issues)
	}
	n := out.Result.Numbers
	z, _ := FinalSizeFraction(2.5)
	near(t, "analytic final size", n.AnalyticFinalSize, z, 0)
	h, _ := HerdImmunityThreshold(2.5)
	near(t, "herd immunity", n.HerdImmunityThreshold, h, 0)
	if n.PeakInfectious <= 0 || n.PeakDay <= 0 || n.DoublingTimeDays == nil || n.HalvingTimeDays != nil {
		t.Errorf("key numbers: %+v", n)
	}
	near(t, "R_eff at day 0", n.ReffStart, 2.5*(1e6-10)/1e6, 1e-12)
	if n.GrowthWindow == nil || n.GrowthWindow.StartDay != 0 {
		t.Errorf("R_eff starts above 1: %+v", n.GrowthWindow)
	}
	if len(out.Result.Incidence) != len(out.Result.Trajectory.Times)-1 {
		t.Error("incidence length")
	}
	// Reproduces the JavaScript baseline digest (bench/results/js-core.json): peak infectious 131315.899...
	near(t, "peak equals the JavaScript result", n.PeakInfectious, 131315.89907069944, 1e-6)

	bad := s
	bad.Params.R0 = math.NaN()
	bad.Params.Population = 0
	o2, err := RunScenario(bad)
	if err != nil || o2.Result != nil || len(o2.Issues) < 2 {
		t.Errorf("invalid input is reported as issues, not errors: %v %+v", err, o2)
	}
	long := s
	long.Params.R0, long.Params.HorizonDays, long.Interventions = 1.5, 40, nil
	o3, _ := RunScenario(long)
	if !o3.Result.Numbers.StillOngoing {
		t.Error("an epidemic still running at the end of the window must be flagged")
	}
	v := Scenario{Params: testParams(), Interventions: []Intervention{{Type: Vaccination, StartDay: 0, EndDay: 150, Strength: 0.05}}, Seed: 1}
	v.Params.Model, v.Params.VaccineEfficacy, v.Params.R0 = SEIRV, 1, 3
	o4, err := RunScenario(v)
	if err != nil || o4.Result.Numbers.TotalVaccinated <= 0 || o4.Result.Numbers.ReffEnd >= 1 {
		t.Errorf("vaccination must count doses and push R_eff below 1: %v %+v", err, o4.Result)
	}
}

func TestDescribeDifference(t *testing.T) {
	base := KeyNumbers{PeakInfectious: 1000, PeakDay: 100, AttackRate: 0.8}
	other := KeyNumbers{PeakInfectious: 580, PeakDay: 111, AttackRate: 0.7}
	got := DescribeDifference(base, other)
	if got != "peak reduced by 42%, delayed by 11 days, total infected down 10.0 percentage points" {
		t.Errorf("got %q", got)
	}
	same := DescribeDifference(base, base)
	if same != "peak size about the same, peak day about the same" {
		t.Errorf("got %q", same)
	}
}

var allowedHosts = map[string]bool{
	"github.com": true, "doi.org": true, "pmc.ncbi.nlm.nih.gov": true, "pubmed.ncbi.nlm.nih.gov": true,
	"data.cdc.gov": true, "www.cdc.gov": true, "www.census.gov": true, "www2.census.gov": true, "www.usa.gov": true,
}

func TestPresets(t *testing.T) {
	presets := Presets()
	if len(presets) != 7 {
		t.Fatalf("want 7 presets, got %d", len(presets))
	}
	ids := map[string]bool{}
	for _, pr := range presets {
		if ids[pr.ID] {
			t.Errorf("duplicate id %s", pr.ID)
		}
		ids[pr.ID] = true
		values := []*PresetValue{&pr.R0, pr.IncubationDays, &pr.InfectiousDays}
		assumed := true
		inc := 1.0
		for _, v := range values {
			if v == nil {
				continue
			}
			if !(v.Low <= v.Value && v.Value <= v.High) || len(v.How) <= 10 {
				t.Errorf("%s: inconsistent value %+v", pr.ID, *v)
			}
			assumed = assumed && v.Kind == "assumed"
		}
		if pr.IncubationDays != nil {
			inc = pr.IncubationDays.Value
		}
		if _, err := UserToInternal(UserParams{Model: pr.Model, R0: pr.R0.Value, IncubationDays: inc, InfectiousDays: pr.InfectiousDays.Value, Population: 1e6, InitialInfected: 10, HorizonDays: 300}); err != nil {
			t.Errorf("%s: not convertible to valid parameters: %v", pr.ID, err)
		}
		if assumed {
			if len(pr.Sources) != 0 {
				t.Errorf("%s: assumed values need no sources", pr.ID)
			}
			continue
		}
		if len(pr.Sources) == 0 {
			t.Errorf("%s: needs at least one source", pr.ID)
		}
		for _, s := range pr.Sources {
			u, err := url.Parse(s.URL)
			if err != nil || !strings.HasPrefix(s.URL, "https://") || !allowedHosts[u.Hostname()] {
				t.Errorf("%s: source %s is not an https link on the allowlist", pr.ID, s.URL)
			}
		}
	}
}
