// Command eval runs the known cases through a provider and prints one report. Exit status 1 if any request
// failed, or if the share of automatic answers that were wrong goes over -max-wrong, so it can gate
// a change. A dead model server therefore fails.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"example.com/decisions/decide"
)

func main() {
	prov := flag.String("provider", "mock-jev", "mock-jev | mock-openai | local")
	cases := flag.String("cases", "testdata/cases.jsonl", "JSON lines: id, text, expect")
	local := flag.String("local-url", "http://localhost:11434", "Ollama address (loopback only)")
	maxWrong := flag.Float64("max-wrong", 0.05, "fail if auto-wrong rate is above this")
	flag.Parse()

	p, closeFn, err := decide.NewProvider(*prov, *local)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer closeFn()
	f, err := os.Open(*cases)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer f.Close()
	cs, err := decide.LoadCases(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	rep := decide.Run(ctx, p, decide.PurposeQuestion(), decide.DefaultPolicy(), cs)
	fmt.Print(rep)
	if err := decide.Gate(rep, *maxWrong); err != nil {
		fmt.Printf("FAIL: %v\n", err)
		os.Exit(1)
	}
}
