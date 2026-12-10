package llm

import (
	"yunion.io/x/jsonutils"

	"yunion.io/x/onecloud/pkg/apis"
	"yunion.io/x/onecloud/pkg/mcclient/options"
)

type LLMEvalTaskShowOptions struct {
	options.BaseShowOptions
}

func (o *LLMEvalTaskShowOptions) Params() (jsonutils.JSONObject, error) {
	return options.ListStructToParams(o)
}

type LLMEvalTaskListOptions struct {
	options.BaseListOptions

	LLMId           string `json:"llm_id" token:"llm" help:"filter by LLM id or name"`
	LLMDeploymentId string `json:"llm_deployment_id" token:"llm-deployment" help:"filter by LLM deployment id or name"`
	State           string `json:"state" choices:"pending|queued|running|completed|stopped|error" help:"filter by state"`
	Backend         string `json:"backend" choices:"evalscope" help:"filter by evaluator backend"`
}

func (o *LLMEvalTaskListOptions) Params() (jsonutils.JSONObject, error) {
	return options.ListStructToParams(o)
}

type LLMEvalTaskCreateOptions struct {
	apis.VirtualResourceCreateInput

	LLMId           string `json:"llm_id" token:"llm" help:"target LLM id or name"`
	LLMDeploymentId string `json:"llm_deployment_id" token:"llm-deployment" help:"target LLM deployment id or name"`
	Backend         string `json:"backend" default:"evalscope" choices:"evalscope" help:"evaluator backend"`
	EvalImage       string `json:"eval_image" help:"evaluator llm_image id or name"`

	Model         string `json:"model" help:"served model name; required for an external target"`
	TargetUrl     string `json:"target_url" help:"external OpenAI-compatible service root, mutually exclusive with llm"`
	ApiKey        string `json:"api_key" help:"API key for an external target; never returned by list or get"`
	JudgeApiKey   string `json:"judge_api_key" help:"API key for the judge model; never returned by list or get"`
	NetworkId     string `json:"network_id" help:"network used by the evaluation runner"`
	ModelReportId string `json:"model_report_id" help:"name the reports are filed under; defaults to the model"`

	Datasets         []string `json:"datasets" help:"EvalScope benchmark names, e.g. mmlu, gsm8k; repeatable or comma separated"`
	DatasetArgs      string   `json:"dataset_args" help:"JSON object of per-dataset arguments, keyed by dataset name"`
	LocalDatasetPath string   `json:"local_dataset_path" help:"offline dataset file for a single dataset; multi-dataset runs must use dataset_args.*.local_path"`
	EvalPackageId    string   `json:"eval_package_id" help:"offline dataset package id or name"`

	FewShotNum       int    `json:"few_shot_num" help:"few-shot examples per sample, applied to every dataset"`
	GenerationConfig string `json:"generation_config" help:"JSON object of sampling parameters, e.g. {\"temperature\":0}"`
	Seed             int    `json:"seed" help:"random seed; keep it fixed to compare two runs"`
	Repeats          int    `json:"repeats" help:"generations per sample, for pass@k / avg@k / maj@k"`
	EvalBatchSize    int    `json:"eval_batch_size" help:"concurrent requests to the target"`
	Limit            int    `json:"limit" help:"evaluate at most this many samples per subset; use it as a smoke run"`
	Judge            string `json:"judge" help:"JSON object describing the LLM-as-judge configuration"`

	IgnoreErrors  bool  `json:"ignore_errors" help:"keep going when individual samples error out; off by default"`
	CollectPerf   *bool `json:"collect_perf" help:"collect latency and throughput while generating (default true)"`
	SkipPreflight bool  `json:"skip_preflight" help:"skip the one-sample probe that catches auth and extraction failures before the full run"`

	MaxDurationSeconds int  `json:"max_duration_seconds" help:"abort the run after this many seconds"`
	KeepRunner         bool `json:"keep_runner" help:"keep the runner container after the run completes or fails"`

	RunnerCPU      int `json:"runner_cpu" help:"evaluator container CPU; 0 uses the service default"`
	RunnerMemoryMB int `json:"runner_memory_mb" help:"evaluator container memory in MB; 0 uses the service default"`

	Quantization string `json:"quantization" help:"precision label stored in target_snapshot for gate compare, e.g. BF16, FP8, Q4_K_M"`
	ModelSpecId  string `json:"model_spec_id" help:"catalog model_spec_id stored in target_snapshot for gate compare"`
}

func (o *LLMEvalTaskCreateOptions) Params() (jsonutils.JSONObject, error) {
	return jsonutils.Marshal(o), nil
}

type LLMEvalTaskUpdateOptions struct {
	options.BaseIdOptions

	Name             string   `json:"name,omitempty"`
	Description      *string  `json:"description,omitempty"`
	Model            *string  `json:"model,omitempty"`
	TargetUrl        *string  `json:"target_url,omitempty"`
	ApiKey           *string  `json:"api_key,omitempty"`
	JudgeApiKey      *string  `json:"judge_api_key,omitempty"`
	NetworkId        *string  `json:"network_id,omitempty"`
	Datasets         []string `json:"datasets,omitempty"`
	DatasetArgs      *string  `json:"dataset_args,omitempty"`
	FewShotNum       *int     `json:"few_shot_num,omitempty"`
	GenerationConfig *string  `json:"generation_config,omitempty"`
	Seed             *int     `json:"seed,omitempty"`
	Repeats          *int     `json:"repeats,omitempty"`
	EvalBatchSize    *int     `json:"eval_batch_size,omitempty"`
	Limit            *int     `json:"limit,omitempty"`
	Judge            *string  `json:"judge,omitempty"`
	// MaxDurationSeconds caps how long the platform waits for a detached run;
	// 0 keeps the auto estimate. Editable after the run so a later retry can
	// wait longer (or fail faster) without recreating the task.
	MaxDurationSeconds *int  `json:"max_duration_seconds,omitempty"`
	KeepRunner         *bool `json:"keep_runner,omitempty" negative:"no-keep-runner" help:"keep the runner after the run; --no-keep-runner releases a runner still alive"`
}

func (o *LLMEvalTaskUpdateOptions) GetId() string {
	return o.ID
}

func (o *LLMEvalTaskUpdateOptions) Params() (jsonutils.JSONObject, error) {
	return options.StructToParams(o)
}

type LLMEvalTaskRetryOptions struct {
	options.BaseIdOptions

	ReuseRunner bool `json:"reuse_runner" help:"rerun inside the existing runner container"`
	RegradeOnly bool `json:"regrade_only" help:"re-grade the cached predictions instead of generating again"`
}

func (o *LLMEvalTaskRetryOptions) GetId() string {
	return o.ID
}

func (o *LLMEvalTaskRetryOptions) Params() (jsonutils.JSONObject, error) {
	return jsonutils.Marshal(o), nil
}

type LLMEvalTaskDeleteOptions struct {
	options.BaseIdOptions
}

func (o *LLMEvalTaskDeleteOptions) GetId() string {
	return o.ID
}

type LLMEvalTaskStopOptions struct {
	options.BaseIdOptions
}

func (o *LLMEvalTaskStopOptions) GetId() string {
	return o.ID
}

type LLMEvalTaskGateOptions struct {
	options.BaseIdOptions

	BaselineEvalTaskId   string  `json:"baseline_eval_task_id" help:"completed baseline evaluation id or name"`
	Mode                 string  `json:"mode" choices:"same_precision|quantized" help:"compliance budget preset (default same_precision)"`
	BaselineBenchmarkId  string  `json:"baseline_benchmark_id" help:"optional completed GuideLLM baseline for TTFT/TPS"`
	CandidateBenchmarkId string  `json:"candidate_benchmark_id" help:"optional completed GuideLLM candidate for TTFT/TPS"`
	MinStructuredValidity *float64 `json:"min_structured_validity" help:"absolute structured-validity floor (default 0.99)"`
	MaxScoreDegradation   *float64 `json:"max_score_degradation" help:"max average-score drop vs baseline"`
	MaxKeyFieldAccuracyDegradation *float64 `json:"max_key_field_accuracy_degradation" help:"max key-field accuracy drop vs baseline"`
	MaxSemanticConsistencyDegradation *float64 `json:"max_semantic_consistency_degradation" help:"max semantic-consistency drop vs baseline"`
	MaxStructuredValidityDegradation *float64 `json:"max_structured_validity_degradation" help:"max structured-validity drop vs baseline (quantized default 0.01)"`
	MaxTtftMs    *float64 `json:"max_ttft_ms" help:"absolute TTFT ceiling; default is not worse than baseline"`
	MinOutputTps *float64 `json:"min_output_tps" help:"absolute output-TPS floor; default is not worse than baseline"`
}

func (o *LLMEvalTaskGateOptions) GetId() string {
	return o.ID
}

func (o *LLMEvalTaskGateOptions) Params() (jsonutils.JSONObject, error) {
	body := jsonutils.NewDict()
	body.Set("baseline_eval_task_id", jsonutils.NewString(o.BaselineEvalTaskId))
	if o.Mode != "" {
		body.Set("mode", jsonutils.NewString(o.Mode))
	}
	if o.BaselineBenchmarkId != "" {
		body.Set("baseline_benchmark_id", jsonutils.NewString(o.BaselineBenchmarkId))
	}
	if o.CandidateBenchmarkId != "" {
		body.Set("candidate_benchmark_id", jsonutils.NewString(o.CandidateBenchmarkId))
	}
	thresholds := jsonutils.NewDict()
	if o.MinStructuredValidity != nil {
		thresholds.Set("min_structured_validity", jsonutils.NewFloat64(*o.MinStructuredValidity))
	}
	if o.MaxScoreDegradation != nil {
		thresholds.Set("max_score_degradation", jsonutils.NewFloat64(*o.MaxScoreDegradation))
	}
	if o.MaxKeyFieldAccuracyDegradation != nil {
		thresholds.Set("max_key_field_accuracy_degradation", jsonutils.NewFloat64(*o.MaxKeyFieldAccuracyDegradation))
	}
	if o.MaxSemanticConsistencyDegradation != nil {
		thresholds.Set("max_semantic_consistency_degradation", jsonutils.NewFloat64(*o.MaxSemanticConsistencyDegradation))
	}
	if o.MaxStructuredValidityDegradation != nil {
		thresholds.Set("max_structured_validity_degradation", jsonutils.NewFloat64(*o.MaxStructuredValidityDegradation))
	}
	if o.MaxTtftMs != nil {
		thresholds.Set("max_ttft_ms", jsonutils.NewFloat64(*o.MaxTtftMs))
	}
	if o.MinOutputTps != nil {
		thresholds.Set("min_output_tps", jsonutils.NewFloat64(*o.MinOutputTps))
	}
	if thresholds.Size() > 0 {
		body.Set("thresholds", thresholds)
	}
	return body, nil
}

type LLMEvalTaskArtifactOptions struct {
	ID     string `help:"ID or name of evaluation task"`
	Path   string `json:"path" help:"artifact path, e.g. log, spec, reports/<model>/<dataset>.json"`
	Output string `short-token:"o" help:"destination file, if omitted, output to stdout"`
}
