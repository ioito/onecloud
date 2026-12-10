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
	"testing"

	api "yunion.io/x/onecloud/pkg/apis/llm"
)

func TestEvaluateEvalGateSamePrecisionPass(t *testing.T) {
	base := EvalGateSideInput{
		EvalTaskId:            "base",
		AverageScore:          0.80,
		ExtractionFailureRate: 0.0,
		ExtractionBase:        100,
		HasExtraction:         true,
		HasPerf:               true,
		TtftMeanMs:            120,
		OutputTokensPerSecond: 40,
	}
	cand := EvalGateSideInput{
		EvalTaskId:            "cand",
		AverageScore:          0.79, // 1pp drop, within 1.5pp
		ExtractionFailureRate: 0.0,
		ExtractionBase:        100,
		HasExtraction:         true,
		HasPerf:               true,
		TtftMeanMs:            110,
		OutputTokensPerSecond: 42,
	}
	result := EvaluateEvalGate(base, cand, ResolveEvalGatePolicy(api.LLMEvalGateModeSamePrecision, nil))
	if !result.Passed {
		t.Fatalf("expected pass, got %s checks=%+v", result.Message, result.Checks)
	}
	if result.Candidate.StructuredValidity != 1.0 {
		t.Fatalf("validity = %v, want 1.0", result.Candidate.StructuredValidity)
	}
}

func TestEvaluateEvalGateSamePrecisionScoreFail(t *testing.T) {
	base := EvalGateSideInput{
		AverageScore:          0.80,
		ExtractionFailureRate: 0.0,
		ExtractionBase:        10,
		HasExtraction:         true,
	}
	cand := EvalGateSideInput{
		AverageScore:          0.78, // 2pp > 1.5pp
		ExtractionFailureRate: 0.0,
		ExtractionBase:        10,
		HasExtraction:         true,
	}
	result := EvaluateEvalGate(base, cand, ResolveEvalGatePolicy(api.LLMEvalGateModeSamePrecision, nil))
	if result.Passed {
		t.Fatal("expected score degradation failure")
	}
	assertCheckFailed(t, result, api.LLMEvalGateCheckScoreDegradation)
}

func TestEvaluateEvalGateSamePrecisionValidityMustNotDrop(t *testing.T) {
	base := EvalGateSideInput{
		AverageScore:          0.80,
		ExtractionFailureRate: 0.0,
		ExtractionBase:        100,
		HasExtraction:         true,
	}
	cand := EvalGateSideInput{
		AverageScore:          0.80,
		ExtractionFailureRate: 0.02, // 98% validity, still above 99%? no — fails absolute AND baseline
		ExtractionBase:        100,
		HasExtraction:         true,
	}
	result := EvaluateEvalGate(base, cand, ResolveEvalGatePolicy(api.LLMEvalGateModeSamePrecision, nil))
	if result.Passed {
		t.Fatal("expected validity failure")
	}
	assertCheckFailed(t, result, api.LLMEvalGateCheckStructuredValidityAbsolute)
	assertCheckFailed(t, result, api.LLMEvalGateCheckStructuredValidityBaseline)
}

func TestEvaluateEvalGateQuantizedBudgets(t *testing.T) {
	base := EvalGateSideInput{
		AverageScore:          0.80,
		ExtractionFailureRate: 0.0,
		ExtractionBase:        100,
		HasExtraction:         true,
		HasPerf:               true,
		TtftMeanMs:            100,
		OutputTokensPerSecond: 50,
	}
	cand := EvalGateSideInput{
		AverageScore:          0.775, // 2.5pp within 3pp
		ExtractionFailureRate: 0.005, // 0.5pp validity drop within 1pp
		ExtractionBase:        100,
		HasExtraction:         true,
		HasPerf:               true,
		TtftMeanMs:            100,
		OutputTokensPerSecond: 50,
	}
	result := EvaluateEvalGate(base, cand, ResolveEvalGatePolicy(api.LLMEvalGateModeQuantized, nil))
	if !result.Passed {
		t.Fatalf("expected quantized pass, got %s", result.Message)
	}

	cand.AverageScore = 0.76 // 4pp > 3pp
	result = EvaluateEvalGate(base, cand, ResolveEvalGatePolicy(api.LLMEvalGateModeQuantized, nil))
	if result.Passed {
		t.Fatal("expected quantized score failure")
	}
	assertCheckFailed(t, result, api.LLMEvalGateCheckScoreDegradation)
}

func TestEvaluateEvalGatePerfRegression(t *testing.T) {
	base := EvalGateSideInput{
		AverageScore:          0.9,
		ExtractionFailureRate: 0,
		ExtractionBase:        10,
		HasExtraction:         true,
		HasPerf:               true,
		TtftMeanMs:            100,
		OutputTokensPerSecond: 40,
	}
	cand := EvalGateSideInput{
		AverageScore:          0.9,
		ExtractionFailureRate: 0,
		ExtractionBase:        10,
		HasExtraction:         true,
		HasPerf:               true,
		TtftMeanMs:            150,
		OutputTokensPerSecond: 30,
	}
	result := EvaluateEvalGate(base, cand, ResolveEvalGatePolicy(api.LLMEvalGateModeQuantized, nil))
	if result.Passed {
		t.Fatal("expected TTFT/TPS failure")
	}
	assertCheckFailed(t, result, api.LLMEvalGateCheckTtft)
	assertCheckFailed(t, result, api.LLMEvalGateCheckTps)
}

func TestEvaluateEvalGateSkipsPerfWithoutBenchmarks(t *testing.T) {
	base := EvalGateSideInput{
		AverageScore:          0.9,
		ExtractionFailureRate: 0,
		ExtractionBase:        10,
		HasExtraction:         true,
	}
	cand := base
	cand.EvalTaskId = "cand"
	result := EvaluateEvalGate(base, cand, ResolveEvalGatePolicy(api.LLMEvalGateModeSamePrecision, nil))
	if !result.Passed {
		t.Fatalf("expected pass with skipped perf, got %s", result.Message)
	}
	for _, check := range result.Checks {
		if check.Name == api.LLMEvalGateCheckTtft || check.Name == api.LLMEvalGateCheckTps {
			if !check.Skipped {
				t.Fatalf("%s should be skipped", check.Name)
			}
		}
	}
}

func TestParseEvalTargetQuantization(t *testing.T) {
	q, spec := ParseEvalTargetQuantization(`{"quantization":"BF16","model_spec_id":"qwen3-8b-standard-bf16-vllm"}`)
	if q != "BF16" || spec != "qwen3-8b-standard-bf16-vllm" {
		t.Fatalf("got %q %q", q, spec)
	}
	q, spec = ParseEvalTargetQuantization(`{"spec_id":"alt"}`)
	if q != "" || spec != "alt" {
		t.Fatalf("spec_id fallback got %q %q", q, spec)
	}
}

func assertCheckFailed(t *testing.T, result *api.LLMEvalGateResult, name string) {
	t.Helper()
	for _, check := range result.Checks {
		if check.Name == name {
			if check.Passed || check.Skipped {
				t.Fatalf("check %s passed=%v skipped=%v message=%s", name, check.Passed, check.Skipped, check.Message)
			}
			return
		}
	}
	t.Fatalf("check %s missing from %+v", name, result.Checks)
}
