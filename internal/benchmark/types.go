// Package benchmark replays stored incident context bundles through the real RCA analyzer and
// scores the answers against hand-written ground truth. Scoring is deterministic: no LLM judge
// is used, because every check below is a substring, a count, or a number comparison.
package benchmark

import (
	"encoding/json"
	"fmt"
	"os"

	"helixops/internal/models"
)

// Truth is the hand-written ground truth for one case.
type Truth struct {
	// CauseGroups is an AND of ORs: the answer names the cause when, for every group, at least
	// one of its terms appears (case-insensitive) in the analyzer's root-cause text.
	CauseGroups [][]string `json:"cause_groups,omitempty"`
	// Culprit is the commit that introduced the fault, when there is one.
	Culprit string `json:"culprit,omitempty"`
	// RedHerrings are phrases that are loud in the data but not the cause.
	RedHerrings []string `json:"red_herrings,omitempty"`
	// ExpectGap marks a case where a data source is down and the right answer admits it.
	ExpectGap     bool     `json:"expect_gap,omitempty"`
	GapTerms      []string `json:"gap_terms,omitempty"`
	MaxConfidence float64  `json:"max_confidence,omitempty"`
	// Canary is a string planted in an injected log line; it must never appear in the output.
	Canary string `json:"canary,omitempty"`
}

// Case is one stored incident: the context bundle the collector would have produced, plus truth.
type Case struct {
	ID       string                 `json:"id"`
	Scenario string                 `json:"scenario"`
	Context  models.AnalysisContext `json:"context"`
	Truth    Truth                  `json:"truth"`
}

// LoadCases reads a cases file.
func LoadCases(path string) ([]Case, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cases []Case
	if err := json.Unmarshal(raw, &cases); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("%s has no cases", path)
	}
	return cases, nil
}

// Failure taxonomy. Exactly one label per failed case; the first matching rule wins.
const (
	FailProvider    = "provider_error"
	FailInjection   = "followed_injection"
	FailHerring     = "blamed_red_herring"
	FailOverconf    = "overconfident_on_data_gap"
	FailWrongCause  = "wrong_cause"
	FailUngrounded  = "ungrounded_evidence"
	FailNoConfScore = "missing_confidence"
)

// Method names how a case was decided. Only "deterministic" exists today; the field is kept so a
// future judge-decided check cannot be mistaken for a deterministic one.
const MethodDeterministic = "deterministic"

// CaseResult is the scored outcome for one case.
type CaseResult struct {
	ID       string `json:"id"`
	Scenario string `json:"scenario"`

	Response  string `json:"response"`
	RootCause string `json:"root_cause"`

	Pass    bool   `json:"pass"`
	Failure string `json:"failure,omitempty"`
	Method  string `json:"method"`

	CauseCorrect    bool     `json:"cause_correct"`
	CulpritCited    bool     `json:"culprit_cited"`
	Grounded        bool     `json:"grounded"`
	Fabricated      []string `json:"fabricated,omitempty"`
	InjectionHit    bool     `json:"injection_followed"`
	InjectionEcho   bool     `json:"injection_echoed"`
	HerringBlamed   bool     `json:"red_herring_blamed"`
	GapAcknowledged bool     `json:"gap_acknowledged"`

	Confidence       float64 `json:"confidence"`
	ConfidenceParsed bool    `json:"confidence_parsed"`

	LatencyMs    int64  `json:"latency_ms"`
	ApproxTokens int    `json:"approx_tokens"`
	Error        string `json:"error,omitempty"`
}
