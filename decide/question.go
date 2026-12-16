// Package decide holds a provider-neutral question, two small HTTP clients
// (Jev through OpenRouter, and OpenAI's Decisions API), and the confidence rules.
package decide

import (
	"context"
	"errors"
	"fmt"
)

// Kind is the question type. YesNo is "noul" on the Jev side and "predicate" on the OpenAI side.
type Kind string

const (
	Choice Kind = "choice"
	YesNo  Kind = "yesno"
)

// Unclear is the option every choice question should carry, so the model has a way to say "none of these".
const Unclear = "unclear"

type Option struct {
	Key         string
	Description string
}

type Question struct {
	Name         string
	Kind         Kind
	Instructions string
	Options      []Option // choice only
}

// Validate rejects a question the APIs would reject, before any request is made.
func (q Question) Validate() error {
	if q.Name == "" || q.Instructions == "" {
		return errors.New("question needs a name and instructions")
	}
	if q.Kind == YesNo {
		return nil
	}
	if q.Kind != Choice {
		return fmt.Errorf("unknown kind %q", q.Kind)
	}
	if len(q.Options) < 2 {
		return fmt.Errorf("question %q: a choice needs at least two options", q.Name)
	}
	seen := map[string]bool{}
	hasUnclear := false
	for _, o := range q.Options {
		if o.Key == "" || o.Description == "" || seen[o.Key] {
			return fmt.Errorf("question %q: option %q needs a unique key and a description", q.Name, o.Key)
		}
		seen[o.Key] = true
		hasUnclear = hasUnclear || o.Key == Unclear
	}
	if !hasUnclear {
		return fmt.Errorf("question %q: add an %q option", q.Name, Unclear)
	}
	return nil
}

// Answer is the normalised result for one question.
type Answer struct {
	Name    string
	Kind    Kind
	Choice  string             // choice: the top option
	Probs   map[string]float64 // choice: probability per option
	P       float64            // yes/no: probability of yes
	Refused bool               // OpenAI can refuse one question without failing the request
}

// Result is what a provider returns for one request.
type Result struct {
	Model   string // the model that actually answered, as reported in the response
	Answers map[string]Answer
}

// Provider answers a batch of questions about one piece of text.
type Provider interface {
	Decide(ctx context.Context, text string, qs []Question) (Result, error)
}
