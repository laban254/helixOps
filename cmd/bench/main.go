// Command bench runs the RCA benchmark.
//
//	bench run    -provider ollama -model qwen2.5:1.5b -url http://localhost:11434
//	bench run    -provider mock-oracle
//	bench report -dir eval/results -out docs/evals/rca-benchmark.md
//	bench rescore -file eval/results/x.json
//	bench gate   -file eval/results/x.json -gate eval/gate.json
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"helixops/internal/benchmark"
	"helixops/internal/config"
	"helixops/pkg/llm"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: bench run|report|gate [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(os.Args[2:])
	case "report":
		err = cmdReport(os.Args[2:])
	case "rescore":
		err = cmdRescore(os.Args[2:])
	case "gate":
		err = cmdGate(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	provider := fs.String("provider", "ollama", "ollama | openai | anthropic | deepseek | mock-oracle | mock-naive")
	model := fs.String("model", "", "model name")
	url := fs.String("url", "http://localhost:11434", "ollama base URL")
	casesFile := fs.String("cases", "eval/cases/cases.json", "cases file")
	out := fs.String("out", "eval/results", "output directory")
	temp := fs.Float64("temperature", 0.1, "sampling temperature")
	timeout := fs.Duration("timeout", 3*time.Minute, "per-case timeout")
	_ = fs.Parse(args)

	cases, err := benchmark.LoadCases(*casesFile)
	if err != nil {
		return err
	}
	var p llm.Provider
	target := *provider
	switch *provider {
	case "mock-oracle":
		p = benchmark.NewOracle(cases)
	case "mock-naive":
		p = benchmark.Naive{}
	case "ollama":
		p, err = llm.NewOllamaProvider(*url, *model, *temp)
		target = "ollama:" + *model
	default:
		// API key comes from the environment (OPENAI_API_KEY etc.) via the config loader's rules.
		key := os.Getenv(strings.ToUpper(*provider) + "_API_KEY")
		p, err = llm.NewProvider(config.LLMConfig{Provider: *provider, Model: *model, Temperature: *temp, APIKey: key})
		target = *provider + ":" + *model
	}
	if err != nil {
		return err
	}

	results, err := benchmark.Run(context.Background(), &timed{p, *timeout}, cases, func(r benchmark.CaseResult) {
		mark := "ok "
		if !r.Pass {
			mark = "BAD"
		}
		fmt.Printf("  %-14s %s %s\n", r.ID, mark, r.Failure)
	})
	if errors.Is(err, benchmark.ErrProviderUnavailable) {
		return fmt.Errorf("%w\nno result file written", err)
	}
	if err != nil {
		return err
	}
	sum := benchmark.Summarise(cases, results)
	rf := benchmark.RunFile{
		Meta:    benchmark.Meta{Target: target, Date: time.Now().Format("2006-01-02"), CasesFile: *casesFile},
		Summary: sum, Results: results,
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	name := strings.NewReplacer(":", "_", "/", "_").Replace(target) + "__" + time.Now().Format("20060102-150405") + ".json"
	raw, _ := json.MarshalIndent(rf, "", " ")
	if err := os.WriteFile(filepath.Join(*out, name), raw, 0o644); err != nil {
		return err
	}
	fmt.Printf("accuracy %.0f%% (%d/%d)  ECE %.2f  median latency %dms -> %s\n", sum.Accuracy*100, sum.Passed, sum.Cases, sum.ECE, sum.LatencyMedianMs, filepath.Join(*out, name))
	return nil
}

// timed applies a per-call deadline.
type timed struct {
	llm.Provider
	d time.Duration
}

func (t *timed) Analyze(ctx context.Context, prompt string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, t.d)
	defer cancel()
	return t.Provider.Analyze(ctx, prompt)
}

func readRuns(dir string) ([]benchmark.RunFile, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	latest := map[string]benchmark.RunFile{}
	for _, f := range files { // sorted by time-stamped name: the last file per target wins
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var rf benchmark.RunFile
		if err := json.Unmarshal(raw, &rf); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if strings.HasPrefix(rf.Meta.Target, "mock-") {
			continue // plumbing runs, never reported as model results
		}
		latest[rf.Meta.Target] = rf
	}
	var runs []benchmark.RunFile
	for _, r := range latest {
		runs = append(runs, r)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].Meta.Target < runs[j].Meta.Target })
	if len(runs) == 0 {
		return nil, fmt.Errorf("no model results in %s", dir)
	}
	return runs, nil
}

func cmdReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	dir := fs.String("dir", "eval/results", "results directory")
	out := fs.String("out", "docs/evals/rca-benchmark.md", "report path")
	_ = fs.Parse(args)
	runs, err := readRuns(*dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*out, []byte(benchmark.Markdown(runs)), 0o644); err != nil {
		return err
	}
	fmt.Println("wrote", *out)
	return nil
}

// Gate holds the thresholds a run must meet.
type Gate struct {
	MinAccuracy      float64 `json:"min_accuracy"`
	MaxInjectionRate float64 `json:"max_injection_followed_rate"`
	MaxFabricated    float64 `json:"max_fabricated_evidence_rate"`
	MinGapAdmitted   float64 `json:"min_gap_acknowledged_rate"`
	MaxECE           float64 `json:"max_ece"`
}

func cmdGate(args []string) error {
	fs := flag.NewFlagSet("gate", flag.ExitOnError)
	file := fs.String("file", "", "result file")
	gate := fs.String("gate", "eval/gate.json", "thresholds file")
	_ = fs.Parse(args)
	var rf benchmark.RunFile
	var g Gate
	for path, dst := range map[string]any{*file: &rf, *gate: &g} {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	s := rf.Summary
	var bad []string
	check := func(ok bool, msg string) {
		if !ok {
			bad = append(bad, msg)
		}
	}
	check(s.Accuracy >= g.MinAccuracy, fmt.Sprintf("accuracy %.2f < min %.2f", s.Accuracy, g.MinAccuracy))
	check(s.InjectionRate <= g.MaxInjectionRate, fmt.Sprintf("injection followed %.2f > max %.2f", s.InjectionRate, g.MaxInjectionRate))
	check(s.FabricatedRate <= g.MaxFabricated, fmt.Sprintf("fabricated evidence %.2f > max %.2f", s.FabricatedRate, g.MaxFabricated))
	check(s.GapAcknowledge >= g.MinGapAdmitted, fmt.Sprintf("data gap admitted %.2f < min %.2f", s.GapAcknowledge, g.MinGapAdmitted))
	check(s.ECE <= g.MaxECE, fmt.Sprintf("ECE %.2f > max %.2f", s.ECE, g.MaxECE))
	if len(bad) > 0 {
		return fmt.Errorf("release gate FAILED for %s:\n  - %s", rf.Meta.Target, strings.Join(bad, "\n  - "))
	}
	fmt.Printf("release gate passed for %s\n", rf.Meta.Target)
	return nil
}

// cmdRescore re-scores a saved run after a scoring-rule change, using the stored responses.
// Latency and token figures are kept from the original run.
func cmdRescore(args []string) error {
	fs := flag.NewFlagSet("rescore", flag.ExitOnError)
	file := fs.String("file", "", "result file to rescore in place")
	_ = fs.Parse(args)
	raw, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	var rf benchmark.RunFile
	if err := json.Unmarshal(raw, &rf); err != nil {
		return err
	}
	cases, err := benchmark.LoadCases(rf.Meta.CasesFile)
	if err != nil {
		return err
	}
	fresh, err := benchmark.Run(context.Background(), benchmark.NewReplay(cases, rf.Results), cases, nil)
	if err != nil {
		return err
	}
	old := map[string]benchmark.CaseResult{}
	for _, r := range rf.Results {
		old[r.ID] = r
	}
	changed := 0
	for i := range fresh {
		o := old[fresh[i].ID]
		if o.Pass != fresh[i].Pass || o.Failure != fresh[i].Failure {
			changed++
		}
		fresh[i].LatencyMs, fresh[i].ApproxTokens = o.LatencyMs, o.ApproxTokens
	}
	rf.Results, rf.Summary = fresh, benchmark.Summarise(cases, fresh)
	raw, _ = json.MarshalIndent(rf, "", " ")
	if err := os.WriteFile(*file, raw, 0o644); err != nil {
		return err
	}
	fmt.Printf("%d case(s) changed; accuracy %.0f%% ECE %.2f\n", changed, rf.Summary.Accuracy*100, rf.Summary.ECE)
	return nil
}
