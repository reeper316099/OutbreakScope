package sim

import (
	"context"
	"math"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Flat storage for many stochastic realizations plus summaries (bands, peaks, fizzle fraction), and the parallel runner.

// EnsembleData stores many realizations in flat arrays.
type EnsembleData struct {
	// Times are the output times shared by all realizations.
	Times []float64 `json:"times"`
	Count int       `json:"count"`
	// I holds infectious counts: realization r, time k is at r*len(Times)+k.
	I []float64 `json:"I"`
	// CumInfections holds cumulative infections in the same layout.
	CumInfections []float64 `json:"cumInfections"`
	// Major is 1 if the realization was a major outbreak, else 0.
	Major []uint8 `json:"major"`
	// Extinct is 1 if no one was exposed or infectious at the end.
	Extinct []uint8 `json:"extinct"`
}

// Bands are per-time summaries of an ensemble series.
type Bands struct {
	Mean   []float64 `json:"mean"`
	Median []float64 `json:"median"`
	Q025   []float64 `json:"q025"`
	Q25    []float64 `json:"q25"`
	Q75    []float64 `json:"q75"`
	Q975   []float64 `json:"q975"`
}

// Interval is the median and central 95% range of a per-realization number.
type Interval struct {
	Median float64 `json:"median"`
	Low    float64 `json:"low"`
	High   float64 `json:"high"`
}

// EnsembleSummary summarises peaks, peak days, final sizes and the fizzle fraction.
type EnsembleSummary struct {
	Count           int     `json:"count"`
	FractionMajor   float64 `json:"fractionMajor"`
	FractionFizzled float64 `json:"fractionFizzled"`
	// The next three are over major outbreaks only (nil when there are none).
	PeakInfectious    *Interval `json:"peakInfectious"`
	PeakDay           *Interval `json:"peakDay"`
	FinalSizeFraction *Interval `json:"finalSizeFraction"`
	// FinalSizeFractionAll is the final size over all realizations, including fizzled ones.
	FinalSizeFractionAll Interval `json:"finalSizeFractionAll"`
}

// EmptyEnsemble allocates empty storage for count realizations.
func EmptyEnsemble(times []float64, count int) EnsembleData {
	return EnsembleData{
		Times: times, Count: count,
		I: make([]float64, count*len(times)), CumInfections: make([]float64, count*len(times)),
		Major: make([]uint8, count), Extinct: make([]uint8, count),
	}
}

// BandsOf computes the per-time mean, median and quantile bands of "I" or "cumInfections".
func BandsOf(d EnsembleData, series string) (Bands, error) {
	if d.Count < 1 {
		return Bands{}, newParamError("ensemble", CodeOutOfRange, "Need at least one realization.")
	}
	m := len(d.Times)
	src := d.I
	if series == "cumInfections" {
		src = d.CumInfections
	}
	b := Bands{Mean: make([]float64, m), Median: make([]float64, m), Q025: make([]float64, m), Q25: make([]float64, m), Q75: make([]float64, m), Q975: make([]float64, m)}
	col := make([]float64, d.Count)
	for k := 0; k < m; k++ {
		sum := 0.0
		for r := 0; r < d.Count; r++ {
			v := src[r*m+k]
			col[r] = v
			sum += v
		}
		sort.Float64s(col)
		b.Mean[k] = sum / float64(d.Count)
		b.Median[k] = QuantileSorted(col, 0.5)
		b.Q025[k] = QuantileSorted(col, 0.025)
		b.Q25[k] = QuantileSorted(col, 0.25)
		b.Q75[k] = QuantileSorted(col, 0.75)
		b.Q975[k] = QuantileSorted(col, 0.975)
	}
	return b, nil
}

// interval is the median and central 95% range of values; nil for an empty list.
func interval(values []float64) *Interval {
	if len(values) == 0 {
		return nil
	}
	s := append([]float64(nil), values...)
	sort.Float64s(s)
	return &Interval{Median: QuantileSorted(s, 0.5), Low: QuantileSorted(s, 0.025), High: QuantileSorted(s, 0.975)}
}

// SummarizeEnsemble summarises peaks, peak days, final sizes and the fizzle fraction across realizations.
func SummarizeEnsemble(d EnsembleData, population float64) (EnsembleSummary, error) {
	m := len(d.Times)
	var peaks, days, sizesMajor, sizesAll []float64
	major := 0
	for r := 0; r < d.Count; r++ {
		isMajor := d.Major[r] == 1
		if isMajor {
			major++
		}
		best, bestK := -1.0, 0
		for k := 0; k < m; k++ {
			if v := d.I[r*m+k]; v > best {
				best, bestK = v, k
			}
		}
		size := d.CumInfections[r*m+m-1] / population
		sizesAll = append(sizesAll, size)
		if isMajor {
			peaks = append(peaks, best)
			days = append(days, d.Times[bestK])
			sizesMajor = append(sizesMajor, size)
		}
	}
	all := interval(sizesAll)
	if all == nil {
		return EnsembleSummary{}, newParamError("ensemble", CodeOutOfRange, "Need at least one realization.")
	}
	n := float64(d.Count)
	return EnsembleSummary{
		Count: d.Count, FractionMajor: float64(major) / n, FractionFizzled: 1 - float64(major)/n,
		PeakInfectious: interval(peaks), PeakDay: interval(days), FinalSizeFraction: interval(sizesMajor), FinalSizeFractionAll: *all,
	}, nil
}

// TheoreticalMajorProbability is the branching-process probability of a major outbreak, 1 - (1/R0)^k (0 for R0 <= 1).
func TheoreticalMajorProbability(r0 float64, initialInfected int) float64 {
	if r0 <= 1 {
		return 0
	}
	return 1 - math.Pow(1/r0, float64(initialInfected))
}

// StochasticOptionsFor builds the options the app uses for a scenario: the population and initial infected are rounded to whole people.
func StochasticOptionsFor(s Scenario) (StochasticOptions, error) {
	p := s.Params
	rates, err := UserToInternal(p)
	if err != nil {
		return StochasticOptions{}, err
	}
	i0 := int64(math.Max(1, math.Round(p.InitialInfected)))
	return StochasticOptions{
		Model: p.Model, Rates: rates, Population: int64(math.Round(p.Population)), InitialInfected: i0,
		VaccineEfficacy: p.VaccineEfficacy, Schedule: BuildSchedule(s.Interventions, p.HorizonDays),
		HorizonDays: p.HorizonDays, Seed: s.Seed, Method: MethodAuto, OutputTimes: DailyGrid(p.HorizonDays),
	}, nil
}

// EnsembleResult is a finished ensemble run.
type EnsembleResult struct {
	Data   EnsembleData
	Method StochasticMethod
}

// RunEnsemble runs scenario.EnsembleSize realizations on up to `workers` goroutines (0 means all CPUs).
// Realization i always uses PRNG stream i, so the result is identical for any worker count and any scheduling.
// onProgress (optional) is called periodically with the number of finished realizations; cancel the context to stop early.
func RunEnsemble(ctx context.Context, s Scenario, workers int, onProgress func(done, total int)) (EnsembleResult, error) {
	opts, err := StochasticOptionsFor(s)
	if err != nil {
		return EnsembleResult{}, err
	}
	return RunEnsembleWith(ctx, opts, s.EnsembleSize, workers, onProgress)
}

// RunEnsembleWith is RunEnsemble for explicit stochastic options.
func RunEnsembleWith(ctx context.Context, opts StochasticOptions, total, workers int, onProgress func(done, total int)) (EnsembleResult, error) {
	if total < 1 {
		return EnsembleResult{}, newParamError("ensembleSize", CodeOutOfRange, "Need at least one realization.")
	}
	sim, err := NewSimulator(opts)
	if err != nil {
		return EnsembleResult{}, err
	}
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > total {
		workers = total
	}
	times := sim.Times()
	m := len(times)
	data := EmptyEnsemble(times, total)
	var next, done atomic.Int64
	var wg sync.WaitGroup
	var firstErr atomic.Pointer[error]
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := sim.newRecorder()
			for {
				if ctx.Err() != nil || firstErr.Load() != nil {
					return
				}
				r := int(next.Add(1) - 1)
				if r >= total {
					return
				}
				rec.I = data.I[r*m : (r+1)*m] // write straight into the shared storage (disjoint slices, no locking)
				rec.C = data.CumInfections[r*m : (r+1)*m]
				extinct, major, err := sim.run(uint32(r), rec)
				if err != nil {
					firstErr.CompareAndSwap(nil, &err)
					return
				}
				if major {
					data.Major[r] = 1
				}
				if extinct {
					data.Extinct[r] = 1
				}
				done.Add(1)
			}
		}()
	}
	finished := make(chan struct{})
	go func() { wg.Wait(); close(finished) }()
	if onProgress != nil {
		tick := time.NewTicker(40 * time.Millisecond)
		defer tick.Stop()
	loop:
		for {
			select {
			case <-finished:
				break loop
			case <-tick.C:
				onProgress(int(done.Load()), total)
			}
		}
		onProgress(int(done.Load()), total)
	} else {
		<-finished
	}
	if e := firstErr.Load(); e != nil {
		return EnsembleResult{}, *e
	}
	if err := ctx.Err(); err != nil {
		return EnsembleResult{}, err
	}
	return EnsembleResult{Data: data, Method: sim.Method()}, nil
}
