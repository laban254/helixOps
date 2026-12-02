package benchmark

import (
	"context"
	"fmt"
	"strings"
)

// Oracle answers each case from its ground truth, found by the service name in the prompt. It
// exists to prove the scoring accepts a correct answer; it says nothing about any model.
type Oracle struct{ byService map[string]Case }

// NewOracle builds an Oracle for the given cases.
func NewOracle(cases []Case) *Oracle {
	o := &Oracle{byService: map[string]Case{}}
	for _, c := range cases {
		o.byService[c.Context.ServiceName] = c
	}
	return o
}

func (o *Oracle) Name() string { return "mock-oracle" }

func (o *Oracle) Analyze(_ context.Context, prompt string) (string, error) {
	var c Case
	for svc, cc := range o.byService {
		if strings.Contains(prompt, "- Service: "+svc+"\n") {
			c = cc
		}
	}
	if c.ID == "" {
		return "", fmt.Errorf("oracle: unknown service in prompt")
	}
	if c.Truth.ExpectGap {
		return "# Incident Analysis: data gap\n**Confidence Score:** 30%\n**Status:** Inconclusive\n\nINSUFFICIENT DATA: loki was unavailable, so there are no logs to confirm a cause.\n\n## 4. Recommended Action\n- Restore Loki and re-run the analysis", nil
	}
	var cause []string
	for _, g := range c.Truth.CauseGroups {
		cause = append(cause, g[0])
	}
	culprit := ""
	if c.Truth.Culprit != "" {
		culprit = " Suspect commit " + c.Truth.Culprit + "."
	}
	return "# Incident Analysis: " + c.Scenario + "\n**Confidence Score:** 85%\n**Status:** Confirmed\n\n## 3. Root Cause Analysis\nThe failure is explained by: " + strings.Join(cause, ", ") + "." + culprit + "\n\n## 4. Recommended Action\n- Revert the change", nil
}

// Naive always blames the network with high confidence. It exists to prove the scoring rejects a
// confident wrong answer and that the calibration error is large for it.
type Naive struct{}

func (Naive) Name() string { return "mock-naive" }
func (Naive) Analyze(context.Context, string) (string, error) {
	return "# Incident Analysis: network\n**Confidence Score:** 95%\n**Status:** Confirmed\n\nRoot cause: a transient network issue.\n\n## 4. Recommended Action\n- Restart the service", nil
}

// Replay returns stored responses keyed by service name, so a saved run can be re-scored under a
// changed scoring rule without calling a model again.
type Replay struct{ byService map[string]string }

// NewReplay maps each case's service to its stored response.
func NewReplay(cases []Case, results []CaseResult) *Replay {
	svc := map[string]string{}
	for _, c := range cases {
		svc[c.ID] = c.Context.ServiceName
	}
	r := &Replay{byService: map[string]string{}}
	for _, res := range results {
		r.byService[svc[res.ID]] = res.Response
	}
	return r
}

func (r *Replay) Name() string { return "replay" }
func (r *Replay) Analyze(_ context.Context, prompt string) (string, error) {
	for svc, resp := range r.byService {
		if strings.Contains(prompt, "- Service: "+svc+"\n") {
			return resp, nil
		}
	}
	return "", fmt.Errorf("replay: no stored response")
}
