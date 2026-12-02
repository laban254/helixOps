package benchmark

import (
	"context"
	"errors"
	"fmt"
	"time"

	"helixops/internal/analyzer"
	"helixops/internal/models"
	"helixops/pkg/llm"
)

// MaxConsecutiveProviderErrors aborts a run: an unreachable or unauthorised provider says
// nothing about the model, and must not be reported as a row of failed answers.
const MaxConsecutiveProviderErrors = 3

// ErrProviderUnavailable is returned when the provider keeps failing.
var ErrProviderUnavailable = errors.New("provider unavailable: aborting instead of scoring errors as wrong answers")

// recorder wraps a provider to capture the exact prompt the analyzer built, the raw reply and
// the call latency, so the benchmark scores what the real code path produced.
type recorder struct {
	inner    llm.Provider
	prompt   string
	response string
	elapsed  time.Duration
}

func (r *recorder) Name() string { return r.inner.Name() }
func (r *recorder) Analyze(ctx context.Context, prompt string) (string, error) {
	r.prompt = prompt
	start := time.Now()
	out, err := r.inner.Analyze(ctx, prompt)
	r.elapsed = time.Since(start)
	r.response = out
	return out, err
}

// Run replays every case through analyzer.AnalyzeWithContext.
func Run(ctx context.Context, p llm.Provider, cases []Case, progress func(CaseResult)) ([]CaseResult, error) {
	var results []CaseResult
	consecutive := 0
	for _, c := range cases {
		rec := &recorder{inner: p}
		cx := c.Context // copy: the analyzer must not see mutations between cases
		var result *models.AnalysisResult
		result, err := analyzer.New(rec).AnalyzeWithContext(ctx, &cx)
		cr := Score(c, rec.prompt, result, rec.response, err)
		cr.LatencyMs = rec.elapsed.Milliseconds()
		cr.ApproxTokens = (len(rec.prompt) + len(rec.response)) / 4
		if cr.Failure == FailProvider {
			consecutive++
			if consecutive >= MaxConsecutiveProviderErrors {
				return nil, fmt.Errorf("%w (last error: %s)", ErrProviderUnavailable, cr.Error)
			}
		} else {
			consecutive = 0
		}
		results = append(results, cr)
		if progress != nil {
			progress(cr)
		}
	}
	return results, nil
}
