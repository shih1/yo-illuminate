package s1

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"yo-illuminate/backend/internal/types"
)

type GoldenExpectation struct {
	MinP             *int     `json:"minP"`
	MaxP             *int     `json:"maxP"`
	TargetP          *int     `json:"targetP"`
	Tone             string   `json:"tone"`
	ExpectedCallout  string   `json:"expectedCallout"`
	MinContradiction *float64 `json:"minContradiction"`
	MaxContradiction *float64 `json:"maxContradiction"`
}

type GoldenTestCase struct {
	ID     string            `json:"id"`
	Bucket string            `json:"bucket"`
	State  string            `json:"state"`
	Expect GoldenExpectation `json:"expect"`
}

func LoadBenchmarks() map[string]types.BenchmarkSummary {
	out := make(map[string]types.BenchmarkSummary)
	raw, err := os.ReadFile(AppPaths.BenchmarksPath)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func SaveBenchmarks(m map[string]types.BenchmarkSummary) {
	_ = os.MkdirAll(AppPaths.IlluminateDir, 0o755)
	b, err := json.MarshalIndent(m, "", "  ")
	if err == nil {
		_ = os.WriteFile(AppPaths.BenchmarksPath, append(b, '\n'), 0o644)
	}
}

func CheckGoldenExpectation(tc GoldenTestCase, res *types.ImpulseResult) []string {
	exp := tc.Expect
	var failures []string
	if exp.MinP != nil && res.PPercent < *exp.MinP {
		failures = append(failures, fmt.Sprintf("P %d%% < %d%%", res.PPercent, *exp.MinP))
	}
	if exp.MaxP != nil && res.PPercent > *exp.MaxP {
		failures = append(failures, fmt.Sprintf("P %d%% > %d%%", res.PPercent, *exp.MaxP))
	}
	if exp.Tone != "" && res.Tone != exp.Tone {
		failures = append(failures, fmt.Sprintf("tone %s != %s", res.Tone, exp.Tone))
	}
	_, hasCnfl := res.Probes["contradiction"]
	if exp.ExpectedCallout != "" && hasCnfl && res.Callout != exp.ExpectedCallout {
		failures = append(failures, fmt.Sprintf("callout %q != %q", res.Callout, exp.ExpectedCallout))
	}
	if exp.MinContradiction != nil && hasCnfl && res.Probes["contradiction"] < *exp.MinContradiction {
		failures = append(failures, fmt.Sprintf("cnfl %.4f < %.4f", res.Probes["contradiction"], *exp.MinContradiction))
	}
	if exp.MaxContradiction != nil && hasCnfl && res.Probes["contradiction"] > *exp.MaxContradiction {
		failures = append(failures, fmt.Sprintf("cnfl %.4f > %.4f", res.Probes["contradiction"], *exp.MaxContradiction))
	}
	if failures == nil {
		failures = []string{}
	}
	return failures
}

type GoldenSuiteOptions struct {
	CasesPath         string
	Filter            string
	Persist           bool
	IncludeFullResult bool
}

type GoldenSuiteRun struct {
	OK         bool                              `json:"ok"`
	Error      string                            `json:"error,omitempty"`
	Benchmark  *types.BenchmarkSummary           `json:"benchmark,omitempty"`
	Benchmarks map[string]types.BenchmarkSummary `json:"benchmarks,omitempty"`
	Registry   *types.RegistrySnapshot           `json:"registry,omitempty"`
}

func RunGoldenSuite(target types.ModelEntry, opts GoldenSuiteOptions) GoldenSuiteRun {
	casesPath := opts.CasesPath
	if casesPath == "" {
		casesPath = AppPaths.GoldenCasesPath
	}
	raw, err := os.ReadFile(casesPath)
	if err != nil {
		return GoldenSuiteRun{OK: false, Error: fmt.Sprintf("Golden suite not found at %s", casesPath)}
	}
	var cases []GoldenTestCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		return GoldenSuiteRun{OK: false, Error: err.Error()}
	}
	if f := strings.TrimSpace(opts.Filter); f != "" {
		var filtered []GoldenTestCase
		for _, c := range cases {
			if strings.Contains(c.ID, f) || strings.Contains(c.Bucket, f) {
				filtered = append(filtered, c)
			}
		}
		cases = filtered
	}

	endpoint := target.Endpoint
	if endpoint == "" {
		endpoint = EffectiveDefaultS1URL()
	}
	apiModel := target.APIModel
	if apiModel == "" {
		apiModel = "clef-flash"
	}
	probeBank := target.ProbeBank
	if probeBank == "" {
		probeBank = DefaultProbeBank
	}

	results := make([]types.GoldenCaseResult, 0, len(cases))
	passedCount := 0
	var totalLatency int64

	for _, tc := range cases {
		res, err := ProbeSystemOne(tc.State, ProbeOptions{
			Endpoint:  endpoint,
			Model:     apiModel,
			ProbeBank: probeBank,
		})
		if err != nil {
			return GoldenSuiteRun{OK: false, Error: err.Error()}
		}
		failures := CheckGoldenExpectation(tc, res)
		passed := len(failures) == 0
		if passed {
			passedCount++
		}
		if res.LatencyMs != nil {
			totalLatency += *res.LatencyMs
		}
		item := types.GoldenCaseResult{
			ID:          tc.ID,
			Bucket:      tc.Bucket,
			Passed:      passed,
			Failures:    failures,
			PPercent:    res.PPercent,
			Tone:        res.Tone,
			Callout:     res.Callout,
			LatencyMs:   res.LatencyMs,
			InputTokens: res.InputTokens,
		}
		if opts.IncludeFullResult {
			item.Result = res
		}
		results = append(results, item)
	}

	var goldenSum, goldenCount int
	for _, r := range results {
		if r.Bucket == "golden_complete" {
			goldenSum += r.PPercent
			goldenCount++
		}
	}
	var meanGoldenP *int
	if goldenCount > 0 {
		m := int(math.Round(float64(goldenSum) / float64(goldenCount)))
		meanGoldenP = &m
	}
	var avgLat *int64
	if len(results) > 0 {
		a := int64(math.Round(float64(totalLatency) / float64(len(results))))
		avgLat = &a
	}

	leanCases := make([]types.GoldenCaseResult, len(results))
	for i, r := range results {
		leanCases[i] = r
		if !opts.IncludeFullResult {
			leanCases[i].Result = nil
		}
	}

	summary := types.BenchmarkSummary{
		ModelID:      target.ID,
		ModelName:    target.Name,
		ProbeBank:    probeBank,
		RanAt:        time.Now().UTC().Format(time.RFC3339),
		Passed:       passedCount,
		Total:        len(results),
		AvgLatencyMs: avgLat,
		MeanGoldenP:  meanGoldenP,
		Cases:        leanCases,
	}

	var allBench map[string]types.BenchmarkSummary
	if opts.Persist && target.ID != "" {
		allBench = LoadBenchmarks()
		allBench[target.ID] = summary
		SaveBenchmarks(allBench)
	}

	return GoldenSuiteRun{
		OK:         true,
		Benchmark:  &summary,
		Benchmarks: allBench,
	}
}
