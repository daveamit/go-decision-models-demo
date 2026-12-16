// Command purpose sorts a sample of Lending Club loans by purpose from the text the borrower wrote,
// and flags the ones a person should read. The dataset's own purpose field is the borrower's pick,
// so "agree" below means agreement with that pick, which is itself a noisy label.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"example.com/decisions/decide"
	"example.com/decisions/lc"
)

func main() {
	prov := flag.String("provider", "mock-jev", "mock-jev | mock-openai | local")
	csvPath := flag.String("csv", "", "path to LC_loans_granting_model_dataset.csv")
	n := flag.Int("n", 500, "how many loans to sample")
	local := flag.String("local-url", "http://localhost:11434", "Ollama address (loopback only)")
	flag.Parse()
	if *csvPath == "" {
		fmt.Fprintln(os.Stderr, "need -csv")
		os.Exit(2)
	}
	fmt.Println("data:", lc.Citation)

	sample, total, err := pick(*csvPath, *n)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	p, closeFn, err := decide.NewProvider(*prov, *local)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer closeFn()

	q, pol := decide.PurposeQuestion(), decide.DefaultPolicy()
	var auto, agree, review, failed int
	var lat []time.Duration
	models := map[string]int{}
	for _, l := range sample {
		t0 := time.Now()
		res, err := p.Decide(context.Background(), l.Text(), []decide.Question{q})
		lat = append(lat, time.Since(t0))
		if err != nil {
			failed++
			review++
			continue
		}
		models[res.Model]++
		out := pol.Apply(res.Answers[q.Name], res.Model)
		if out.Action == decide.Review {
			review++
			continue
		}
		auto++
		if out.Option == l.Purpose {
			agree++
		}
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	fmt.Printf("provider=%s eligible_loans=%d sampled=%d models=%v\n", *prov, total, len(sample), models)
	fmt.Printf("auto=%d review=%d failed=%d\n", auto, review, failed)
	if auto > 0 {
		fmt.Printf("of auto, agree with borrower's own purpose field: %d/%d (%.1f%%)\n", agree, auto, 100*float64(agree)/float64(auto))
	}
	if len(lat) > 0 {
		fmt.Printf("request time: median %v, p95 %v\n", lat[len(lat)/2].Round(time.Millisecond), lat[len(lat)*95/100].Round(time.Millisecond))
	}
}

// pick takes every k-th loan that has borrower text of a useful length, so the sample is spread
// over the whole file and the same every run.
func pick(path string, n int) ([]lc.Loan, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	var eligible []lc.Loan
	err = lc.Read(f, func(l lc.Loan) error {
		if len(l.Desc) >= 40 && len(l.Desc) <= 1500 {
			eligible = append(eligible, lc.Loan{ID: l.ID, Purpose: l.Purpose, Title: l.Title, Desc: l.Desc})
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	step := len(eligible) / n
	if step < 1 {
		step = 1
	}
	var out []lc.Loan
	for i := 0; i < len(eligible) && len(out) < n; i += step {
		out = append(out, eligible[i])
	}
	return out, len(eligible), nil
}
