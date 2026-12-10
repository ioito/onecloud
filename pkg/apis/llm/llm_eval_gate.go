package llm

import (
	"reflect"

	"yunion.io/x/jsonutils"
	"yunion.io/x/pkg/gotypes"
)

// Migration / quantization compliance modes for llm_eval_task gate checks.
const (
	// LLMEvalGateModeSamePrecision compares a migrated deployment that claims
	// the same numeric precision as the baseline (e.g. BF16 → BF16 on another
	// backend). Score and structured-validity budgets are tight.
	LLMEvalGateModeSamePrecision = "same_precision"
	// LLMEvalGateModeQuantized compares a quantized candidate against an
	// FP16/BF16 (or other full-precision) baseline. Score and structured-
	// validity budgets are looser; TTFT/TPS must still not regress past the
	// baseline thresholds.
	LLMEvalGateModeQuantized = "quantized"
)

// Default gate budgets. Absolute rates are in [0,1]; degradation is in
// absolute percentage points (0.015 == 1.5pp).
const (
	LLMEvalGateDefaultMinStructuredValidity           = 0.99
	LLMEvalGateDefaultSamePrecisionScoreDegradation   = 0.015
	LLMEvalGateDefaultQuantizedScoreDegradation       = 0.03
	LLMEvalGateDefaultQuantizedValidityDegradation    = 0.01
)

// LLMEvalGateCheckName identifies one atomic gate verdict.
const (
	LLMEvalGateCheckStructuredValidityAbsolute = "structured_validity_absolute"
	LLMEvalGateCheckStructuredValidityBaseline = "structured_validity_vs_baseline"
	LLMEvalGateCheckScoreDegradation           = "score_degradation"
	LLMEvalGateCheckKeyFieldAccuracy           = "key_field_accuracy_degradation"
	LLMEvalGateCheckSemanticConsistency        = "semantic_consistency_degradation"
	LLMEvalGateCheckTtft                       = "ttft_vs_baseline"
	LLMEvalGateCheckTps                        = "tps_vs_baseline"
)

// LLMEvalGateThresholds are the numeric budgets a gate run enforces. Zero /
// omitted fields fall back to the mode defaults above. Callers that need a
// one-off tighter budget can override individual fields without inventing a
// new mode.
type LLMEvalGateThresholds struct {
	// MinStructuredValidity is the absolute floor (default 0.99).
	MinStructuredValidity *float64 `json:"min_structured_validity,omitempty"`
	// MaxScoreDegradation caps AverageScore(baseline) - AverageScore(candidate).
	MaxScoreDegradation *float64 `json:"max_score_degradation,omitempty"`
	// MaxKeyFieldAccuracyDegradation caps the key-field accuracy drop. When
	// the report does not carry a dedicated key-field metric the gate falls
	// back to AverageScore so same-precision migrations still have a budget.
	MaxKeyFieldAccuracyDegradation *float64 `json:"max_key_field_accuracy_degradation,omitempty"`
	// MaxSemanticConsistencyDegradation caps the semantic-consistency drop.
	// Same fallback as key-field accuracy when the metric is absent.
	MaxSemanticConsistencyDegradation *float64 `json:"max_semantic_consistency_degradation,omitempty"`
	// MaxStructuredValidityDegradation caps validity(baseline) - validity(candidate).
	// Same-precision mode also requires candidate >= baseline regardless of
	// this budget; quantized mode uses the budget (default 0.01).
	MaxStructuredValidityDegradation *float64 `json:"max_structured_validity_degradation,omitempty"`
	// MaxTtftMs is an absolute ceiling for candidate TTFT mean. When unset the
	// gate requires candidate TTFT mean <= baseline TTFT mean.
	MaxTtftMs *float64 `json:"max_ttft_ms,omitempty"`
	// MinOutputTps is an absolute floor for candidate output tokens/s. When
	// unset the gate requires candidate TPS >= baseline TPS.
	MinOutputTps *float64 `json:"min_output_tps,omitempty"`
}

// LLMEvalGateInput is the body of POST /llm_eval_tasks/<candidate>/gate.
// The action target is the candidate evaluation; BaselineEvalTaskId is the
// migration / quantization baseline that must already be completed.
type LLMEvalGateInput struct {
	BaselineEvalTaskId string `json:"baseline_eval_task_id"`

	// Mode selects the default budgets. Empty defaults to same_precision.
	Mode string `json:"mode,omitempty"`

	// Optional GuideLLM benchmark pair for TTFT/TPS checks. Both must be set
	// (and completed) for those checks to run; otherwise the perf checks are
	// reported as skipped rather than failed.
	BaselineBenchmarkId  string `json:"baseline_benchmark_id,omitempty"`
	CandidateBenchmarkId string `json:"candidate_benchmark_id,omitempty"`

	Thresholds *LLMEvalGateThresholds `json:"thresholds,omitempty"`
}

// LLMEvalGateMetricSide is one side of a numeric comparison.
type LLMEvalGateMetricSide struct {
	Value   float64 `json:"value"`
	Present bool    `json:"present"`
	Source  string  `json:"source,omitempty"`
}

// LLMEvalGateCheck is one named check inside a gate result.
type LLMEvalGateCheck struct {
	Name    string  `json:"name"`
	Passed  bool    `json:"passed"`
	Skipped bool    `json:"skipped,omitempty"`
	Message string  `json:"message,omitempty"`
	Budget  float64 `json:"budget,omitempty"`
	Delta   float64 `json:"delta,omitempty"`

	Baseline  LLMEvalGateMetricSide `json:"baseline"`
	Candidate LLMEvalGateMetricSide `json:"candidate"`
}

// LLMEvalGateSideSummary is the rolled-up metrics the gate read from one
// evaluation (and optionally one benchmark).
type LLMEvalGateSideSummary struct {
	EvalTaskId          string  `json:"eval_task_id"`
	EvalTaskName        string  `json:"eval_task_name,omitempty"`
	State               string  `json:"state,omitempty"`
	AverageScore        float64 `json:"average_score"`
	StructuredValidity  float64 `json:"structured_validity"`
	KeyFieldAccuracy    float64 `json:"key_field_accuracy"`
	SemanticConsistency float64 `json:"semantic_consistency"`
	// ValiditySource records how StructuredValidity was derived
	// (extraction_success | report_field | unavailable).
	ValiditySource string `json:"validity_source,omitempty"`
	// ScoreSource records how KeyFieldAccuracy / SemanticConsistency were
	// derived when dedicated metrics are absent (average_score | report_field).
	ScoreSource string `json:"score_source,omitempty"`

	Quantization string `json:"quantization,omitempty"`
	ModelSpecId  string `json:"model_spec_id,omitempty"`

	BenchmarkId            string  `json:"benchmark_id,omitempty"`
	TtftMeanMs             float64 `json:"ttft_mean_ms,omitempty"`
	OutputTokensPerSecond  float64 `json:"output_tokens_per_second,omitempty"`
	PerfPresent            bool    `json:"perf_present,omitempty"`
}

// LLMEvalGateResult is the pass/fail verdict for one candidate vs baseline.
type LLMEvalGateResult struct {
	Passed  bool   `json:"passed"`
	Mode    string `json:"mode"`
	Message string `json:"message,omitempty"`

	Baseline  LLMEvalGateSideSummary `json:"baseline"`
	Candidate LLMEvalGateSideSummary `json:"candidate"`
	Checks    []LLMEvalGateCheck     `json:"checks"`
}

func (r *LLMEvalGateResult) String() string {
	return jsonutils.Marshal(r).String()
}

func (r *LLMEvalGateResult) IsZero() bool {
	return r == nil || (r.Mode == "" && len(r.Checks) == 0 && r.Baseline.EvalTaskId == "")
}

func init() {
	gotypes.RegisterSerializable(reflect.TypeOf(new(LLMEvalGateResult)), func() gotypes.ISerializable {
		return new(LLMEvalGateResult)
	})
}
