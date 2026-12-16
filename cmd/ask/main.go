// Command ask sends one piece of text through the purpose question and prints every probability and the time taken.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"example.com/decisions/decide"
)

func main() {
	prov := flag.String("provider", "local", "mock-jev | mock-openai | local")
	text := flag.String("text", "", "borrower text")
	runs := flag.Int("runs", 1, "repeat the same call this many times and print each time")
	local := flag.String("local-url", "http://localhost:11434", "Ollama address (loopback only)")
	flag.Parse()
	if *text == "" {
		fmt.Fprintln(os.Stderr, "need -text")
		os.Exit(2)
	}
	p, closeFn, err := decide.NewProvider(*prov, *local)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer closeFn()
	q := decide.PurposeQuestion()
	for i := 0; i < *runs; i++ {
		t0 := time.Now()
		res, err := p.Decide(context.Background(), *text, []decide.Question{q})
		el := time.Since(t0)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		a := res.Answers[q.Name]
		keys := make([]string, 0, len(a.Probs))
		for k := range a.Probs {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return a.Probs[keys[i]] > a.Probs[keys[j]] })
		fmt.Printf("run %d: model=%s time=%v choice=%s\n", i+1, res.Model, el.Round(time.Millisecond), a.Choice)
		if i == 0 {
			for _, k := range keys[:3] {
				fmt.Printf("  %-20s %.4f\n", k, a.Probs[k])
			}
		}
	}
}
