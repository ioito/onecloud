// Copyright 2019 Yunion
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package benchmark

import (
	"fmt"
	"math"
	"strings"

	"yunion.io/x/jsonutils"

	api "yunion.io/x/onecloud/pkg/apis/llm"
)

// EvalGateSideInput is the numeric view of one completed evaluation (plus an
// optional GuideLLM benchmark) that the gate comparator needs. Keeping this
// free of DB types lets the budgets be unit-tested without spinning a service.
type EvalGateSideInput struct {
	EvalTaskId   string
	EvalTaskName string
	State        string

	AverageScore            float64
	ExtractionFailureRate   float64
	ExtractionBase          int
	HasExtraction           bool
	StructuredValidity      float64
	HasStructuredValidity   bool
	KeyFieldAccuracy        float64
	HasKeyFieldAccuracy     bool
	SemanticConsistency     float64
	HasSemanticConsistency  bool

	Quantization string
	ModelSpecId  string

	BenchmarkId           string
	TtftMeanMs            float64
	OutputTokensPerSecond float64
	HasPerf               bool
}

// EvalGatePolicy is the resolved mode + budgets used by EvaluateEvalGate.
type EvalGatePolicy struct {
	Mode       string
	Thresholds api.LLMEvalGateThresholds
}

// ResolveEvalGatePolicy fills defaults for mode and any unset threshold.
func ResolveEvalGatePolicy(mode string, thresholds *api.LLMEvalGateThresholds) EvalGatePolicy {
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode == "" {
		mode = api.LLMEvalGateModeSamePrecision
	}
	out := EvalGatePolicy{Mode: mode}
	if thresholds != nil {
		out.Thresholds = *thresholds
	}
	if out.Thresholds.MinStructuredValidity == nil {
		v := api.LLMEvalGateDefaultMinStructuredValidity
		out.Thresholds.MinStructuredValidity = &v
	}
	scoreBudget := api.LLMEvalGateDefaultSamePrecisionScoreDegradation
	if mode == api.LLMEvalGateModeQuantized {
		scoreBudget = api.LLMEvalGateDefaultQuantizedScoreDegradation
	}
	if out.Thresholds.MaxScoreDegradation == nil {
		v := scoreBudget
		out.Thresholds.MaxScoreDegradation = &v
	}
	if out.Thresholds.MaxKeyFieldAccuracyDegradation == nil {
		v := *out.Thresholds.MaxScoreDegradation
		out.Thresholds.MaxKeyFieldAccuracyDegradation = &v
	}
	if out.Thresholds.MaxSemanticConsistencyDegradation == nil {
		v := *out.Thresholds.MaxScoreDegradation
		out.Thresholds.MaxSemanticConsistencyDegradation = &v
	}
	if out.Thresholds.MaxStructuredValidityDegradation == nil {
		v := 0.0
		if mode == api.LLMEvalGateModeQuantized {
			v = api.LLMEvalGateDefaultQuantizedValidityDegradation
		}
		out.Thresholds.MaxStructuredValidityDegradation = &v
	}
	return out
}

// DeriveStructuredValidity prefers an explicit report field, then falls back
// to 1 - extraction_failure_rate when the run actually performed extraction.
// Runs with no extractor leave Present=false so the absolute/baseline checks
// skip rather than invent a 100% success rate.
func DeriveStructuredValidity(explicit float64, hasExplicit bool, extractionFailureRate float64, extractionBase int) (value float64, present bool, source string) {
	if hasExplicit {
		return clamp01(explicit), true, "report_field"
	}
	if extractionBase > 0 {
		return clamp01(1 - extractionFailureRate), true, "extraction_success"
	}
	return 0, false, "unavailable"
}

// DeriveScoreMetric picks a dedicated metric when present, otherwise the
// evaluation's AverageScore. Migration gates need a number even when the
// dataset only exposes a primary accuracy score.
func DeriveScoreMetric(explicit float64, hasExplicit bool, averageScore float64) (value float64, source string) {
	if hasExplicit {
		return clamp01(explicit), "report_field"
	}
	return clamp01(averageScore), "average_score"
}

// EvaluateEvalGate compares candidate against baseline under the resolved
// policy. Perf checks are skipped (not failed) when either side lacks a
// completed GuideLLM benchmark; capability checks fail closed when the
// underlying metric is missing and the budget requires it.
func EvaluateEvalGate(baseline, candidate EvalGateSideInput, policy EvalGatePolicy) *api.LLMEvalGateResult {
	result := &api.LLMEvalGateResult{
		Mode:      policy.Mode,
		Baseline:  summarizeGateSide(baseline),
		Candidate: summarizeGateSide(candidate),
		Checks:    make([]api.LLMEvalGateCheck, 0, 7),
	}

	baseValidity, baseValidityOK, baseValiditySrc := DeriveStructuredValidity(
		baseline.StructuredValidity, baseline.HasStructuredValidity,
		baseline.ExtractionFailureRate, extractionBaseOrZero(baseline),
	)
	candValidity, candValidityOK, candValiditySrc := DeriveStructuredValidity(
		candidate.StructuredValidity, candidate.HasStructuredValidity,
		candidate.ExtractionFailureRate, extractionBaseOrZero(candidate),
	)
	result.Baseline.StructuredValidity = baseValidity
	result.Baseline.ValiditySource = baseValiditySrc
	result.Candidate.StructuredValidity = candValidity
	result.Candidate.ValiditySource = candValiditySrc

	baseKey, baseKeySrc := DeriveScoreMetric(baseline.KeyFieldAccuracy, baseline.HasKeyFieldAccuracy, baseline.AverageScore)
	candKey, candKeySrc := DeriveScoreMetric(candidate.KeyFieldAccuracy, candidate.HasKeyFieldAccuracy, candidate.AverageScore)
	baseSem, baseSemSrc := DeriveScoreMetric(baseline.SemanticConsistency, baseline.HasSemanticConsistency, baseline.AverageScore)
	candSem, candSemSrc := DeriveScoreMetric(candidate.SemanticConsistency, candidate.HasSemanticConsistency, candidate.AverageScore)
	result.Baseline.KeyFieldAccuracy = baseKey
	result.Baseline.SemanticConsistency = baseSem
	result.Baseline.ScoreSource = joinSources(baseKeySrc, baseSemSrc)
	result.Candidate.KeyFieldAccuracy = candKey
	result.Candidate.SemanticConsistency = candSem
	result.Candidate.ScoreSource = joinSources(candKeySrc, candSemSrc)

	minValidity := *policy.Thresholds.MinStructuredValidity
	result.Checks = append(result.Checks, checkAbsoluteFloor(
		api.LLMEvalGateCheckStructuredValidityAbsolute,
		candValidity, candValidityOK, candValiditySrc,
		minValidity,
		"structured validity",
	))

	switch policy.Mode {
	case api.LLMEvalGateModeQuantized:
		result.Checks = append(result.Checks, checkDegradation(
			api.LLMEvalGateCheckStructuredValidityBaseline,
			baseValidity, baseValidityOK, baseValiditySrc,
			candValidity, candValidityOK, candValiditySrc,
			*policy.Thresholds.MaxStructuredValidityDegradation,
			"structured validity",
		))
	default:
		// Same-precision migrations must not lose any structured validity
		// relative to the baseline, on top of the absolute floor.
		result.Checks = append(result.Checks, checkNotWorse(
			api.LLMEvalGateCheckStructuredValidityBaseline,
			baseValidity, baseValidityOK, baseValiditySrc,
			candValidity, candValidityOK, candValiditySrc,
			"structured validity",
			true,
		))
	}

	result.Checks = append(result.Checks, checkDegradation(
		api.LLMEvalGateCheckScoreDegradation,
		baseline.AverageScore, true, "average_score",
		candidate.AverageScore, true, "average_score",
		*policy.Thresholds.MaxScoreDegradation,
		"average score",
	))
	result.Checks = append(result.Checks, checkDegradation(
		api.LLMEvalGateCheckKeyFieldAccuracy,
		baseKey, true, baseKeySrc,
		candKey, true, candKeySrc,
		*policy.Thresholds.MaxKeyFieldAccuracyDegradation,
		"key-field accuracy",
	))
	result.Checks = append(result.Checks, checkDegradation(
		api.LLMEvalGateCheckSemanticConsistency,
		baseSem, true, baseSemSrc,
		candSem, true, candSemSrc,
		*policy.Thresholds.MaxSemanticConsistencyDegradation,
		"semantic consistency",
	))

	result.Checks = append(result.Checks, checkTtft(baseline, candidate, policy.Thresholds))
	result.Checks = append(result.Checks, checkTps(baseline, candidate, policy.Thresholds))

	failed := make([]string, 0)
	for _, check := range result.Checks {
		if check.Skipped {
			continue
		}
		if !check.Passed {
			failed = append(failed, check.Name)
		}
	}
	result.Passed = len(failed) == 0
	if result.Passed {
		result.Message = "all compliance checks passed"
	} else {
		result.Message = fmt.Sprintf("failed checks: %s", strings.Join(failed, ", "))
	}
	return result
}

func summarizeGateSide(in EvalGateSideInput) api.LLMEvalGateSideSummary {
	return api.LLMEvalGateSideSummary{
		EvalTaskId:            in.EvalTaskId,
		EvalTaskName:          in.EvalTaskName,
		State:                 in.State,
		AverageScore:          in.AverageScore,
		Quantization:          in.Quantization,
		ModelSpecId:           in.ModelSpecId,
		BenchmarkId:           in.BenchmarkId,
		TtftMeanMs:            in.TtftMeanMs,
		OutputTokensPerSecond: in.OutputTokensPerSecond,
		PerfPresent:           in.HasPerf,
	}
}

func extractionBaseOrZero(in EvalGateSideInput) int {
	if in.HasExtraction {
		return in.ExtractionBase
	}
	if in.ExtractionBase > 0 {
		return in.ExtractionBase
	}
	return 0
}

func checkAbsoluteFloor(name string, value float64, present bool, source string, floor float64, label string) api.LLMEvalGateCheck {
	check := api.LLMEvalGateCheck{
		Name:   name,
		Budget: floor,
		Candidate: api.LLMEvalGateMetricSide{
			Value:   value,
			Present: present,
			Source:  source,
		},
	}
	if !present {
		check.Skipped = true
		check.Passed = true
		check.Message = fmt.Sprintf("%s unavailable; absolute floor skipped", label)
		return check
	}
	check.Passed = value+1e-9 >= floor
	check.Delta = value - floor
	if check.Passed {
		check.Message = fmt.Sprintf("%s %.4f >= floor %.4f", label, value, floor)
	} else {
		check.Message = fmt.Sprintf("%s %.4f below floor %.4f", label, value, floor)
	}
	return check
}

func checkDegradation(
	name string,
	base float64, baseOK bool, baseSrc string,
	cand float64, candOK bool, candSrc string,
	budget float64,
	label string,
) api.LLMEvalGateCheck {
	check := api.LLMEvalGateCheck{
		Name:   name,
		Budget: budget,
		Baseline: api.LLMEvalGateMetricSide{
			Value:   base,
			Present: baseOK,
			Source:  baseSrc,
		},
		Candidate: api.LLMEvalGateMetricSide{
			Value:   cand,
			Present: candOK,
			Source:  candSrc,
		},
	}
	if !baseOK || !candOK {
		check.Skipped = true
		check.Passed = true
		check.Message = fmt.Sprintf("%s unavailable on one side; degradation skipped", label)
		return check
	}
	delta := base - cand
	check.Delta = delta
	check.Passed = delta <= budget+1e-9
	if check.Passed {
		check.Message = fmt.Sprintf("%s drop %.4f within budget %.4f", label, delta, budget)
	} else {
		check.Message = fmt.Sprintf("%s drop %.4f exceeds budget %.4f", label, delta, budget)
	}
	return check
}

// checkNotWorse requires candidate >= baseline (higher is better).
func checkNotWorse(
	name string,
	base float64, baseOK bool, baseSrc string,
	cand float64, candOK bool, candSrc string,
	label string,
	higherIsBetter bool,
) api.LLMEvalGateCheck {
	check := api.LLMEvalGateCheck{
		Name: name,
		Baseline: api.LLMEvalGateMetricSide{
			Value:   base,
			Present: baseOK,
			Source:  baseSrc,
		},
		Candidate: api.LLMEvalGateMetricSide{
			Value:   cand,
			Present: candOK,
			Source:  candSrc,
		},
	}
	if !baseOK || !candOK {
		check.Skipped = true
		check.Passed = true
		check.Message = fmt.Sprintf("%s unavailable on one side; baseline compare skipped", label)
		return check
	}
	if higherIsBetter {
		check.Delta = cand - base
		check.Passed = cand+1e-9 >= base
	} else {
		check.Delta = base - cand
		check.Passed = cand <= base+1e-9
	}
	if check.Passed {
		check.Message = fmt.Sprintf("%s candidate %.4f is not worse than baseline %.4f", label, cand, base)
	} else {
		check.Message = fmt.Sprintf("%s candidate %.4f is worse than baseline %.4f", label, cand, base)
	}
	return check
}

func checkTtft(baseline, candidate EvalGateSideInput, thresholds api.LLMEvalGateThresholds) api.LLMEvalGateCheck {
	check := api.LLMEvalGateCheck{
		Name: api.LLMEvalGateCheckTtft,
		Baseline: api.LLMEvalGateMetricSide{
			Value:   baseline.TtftMeanMs,
			Present: baseline.HasPerf,
			Source:  "benchmark_ttft_mean_ms",
		},
		Candidate: api.LLMEvalGateMetricSide{
			Value:   candidate.TtftMeanMs,
			Present: candidate.HasPerf,
			Source:  "benchmark_ttft_mean_ms",
		},
	}
	if !baseline.HasPerf || !candidate.HasPerf {
		check.Skipped = true
		check.Passed = true
		check.Message = "TTFT skipped: provide baseline_benchmark_id and candidate_benchmark_id"
		return check
	}
	if thresholds.MaxTtftMs != nil {
		check.Budget = *thresholds.MaxTtftMs
		check.Delta = candidate.TtftMeanMs - *thresholds.MaxTtftMs
		check.Passed = candidate.TtftMeanMs <= *thresholds.MaxTtftMs+1e-9
		if check.Passed {
			check.Message = fmt.Sprintf("TTFT %.3f ms <= absolute ceiling %.3f ms", candidate.TtftMeanMs, *thresholds.MaxTtftMs)
		} else {
			check.Message = fmt.Sprintf("TTFT %.3f ms exceeds absolute ceiling %.3f ms", candidate.TtftMeanMs, *thresholds.MaxTtftMs)
		}
		return check
	}
	check.Budget = baseline.TtftMeanMs
	check.Delta = candidate.TtftMeanMs - baseline.TtftMeanMs
	check.Passed = candidate.TtftMeanMs <= baseline.TtftMeanMs+1e-9
	if check.Passed {
		check.Message = fmt.Sprintf("TTFT %.3f ms <= baseline %.3f ms", candidate.TtftMeanMs, baseline.TtftMeanMs)
	} else {
		check.Message = fmt.Sprintf("TTFT %.3f ms worse than baseline %.3f ms", candidate.TtftMeanMs, baseline.TtftMeanMs)
	}
	return check
}

func checkTps(baseline, candidate EvalGateSideInput, thresholds api.LLMEvalGateThresholds) api.LLMEvalGateCheck {
	check := api.LLMEvalGateCheck{
		Name: api.LLMEvalGateCheckTps,
		Baseline: api.LLMEvalGateMetricSide{
			Value:   baseline.OutputTokensPerSecond,
			Present: baseline.HasPerf,
			Source:  "benchmark_output_tps",
		},
		Candidate: api.LLMEvalGateMetricSide{
			Value:   candidate.OutputTokensPerSecond,
			Present: candidate.HasPerf,
			Source:  "benchmark_output_tps",
		},
	}
	if !baseline.HasPerf || !candidate.HasPerf {
		check.Skipped = true
		check.Passed = true
		check.Message = "TPS skipped: provide baseline_benchmark_id and candidate_benchmark_id"
		return check
	}
	if thresholds.MinOutputTps != nil {
		check.Budget = *thresholds.MinOutputTps
		check.Delta = candidate.OutputTokensPerSecond - *thresholds.MinOutputTps
		check.Passed = candidate.OutputTokensPerSecond+1e-9 >= *thresholds.MinOutputTps
		if check.Passed {
			check.Message = fmt.Sprintf("output TPS %.3f >= absolute floor %.3f", candidate.OutputTokensPerSecond, *thresholds.MinOutputTps)
		} else {
			check.Message = fmt.Sprintf("output TPS %.3f below absolute floor %.3f", candidate.OutputTokensPerSecond, *thresholds.MinOutputTps)
		}
		return check
	}
	check.Budget = baseline.OutputTokensPerSecond
	check.Delta = candidate.OutputTokensPerSecond - baseline.OutputTokensPerSecond
	check.Passed = candidate.OutputTokensPerSecond+1e-9 >= baseline.OutputTokensPerSecond
	if check.Passed {
		check.Message = fmt.Sprintf("output TPS %.3f >= baseline %.3f", candidate.OutputTokensPerSecond, baseline.OutputTokensPerSecond)
	} else {
		check.Message = fmt.Sprintf("output TPS %.3f worse than baseline %.3f", candidate.OutputTokensPerSecond, baseline.OutputTokensPerSecond)
	}
	return check
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func joinSources(a, b string) string {
	if a == b {
		return a
	}
	return a + "," + b
}

// ParseEvalTargetQuantization extracts quantization / model_spec_id from a
// persisted TargetSnapshot JSON string. Missing keys are not an error.
func ParseEvalTargetQuantization(snapshot string) (quantization, modelSpecId string) {
	snapshot = strings.TrimSpace(snapshot)
	if snapshot == "" {
		return "", ""
	}
	obj, err := jsonutils.ParseString(snapshot)
	if err != nil {
		return "", ""
	}
	dict, ok := obj.(*jsonutils.JSONDict)
	if !ok {
		return "", ""
	}
	quantization, _ = dict.GetString("quantization")
	modelSpecId, _ = dict.GetString("model_spec_id")
	if modelSpecId == "" {
		modelSpecId, _ = dict.GetString("spec_id")
	}
	return strings.TrimSpace(quantization), strings.TrimSpace(modelSpecId)
}
