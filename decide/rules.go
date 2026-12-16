package decide

import (
	"fmt"
	"log/slog"
	"sort"
)

// Action is what the caller is allowed to do with an answer.
type Action string

const (
	Auto   Action = "auto"   // act without a person
	Review Action = "review" // send to a person
)

// Rule is one question's thresholds. They differ per question because a wrong answer costs different amounts.
type Rule struct {
	MinProb   float64 // choice: the top option must have at least this probability
	MinMargin float64 // choice: and beat the runner-up by at least this much
	YesAbove  float64 // yes/no: p >= YesAbove is a confident yes
	NoBelow   float64 // yes/no: p <= NoBelow is a confident no; anything between goes to a person
}

// Policy maps question name to rule. A question with no rule is not allowed to act on its own.
type Policy map[string]Rule

type Outcome struct {
	Question string
	Action   Action
	Option   string  // choice: the option; yes/no: "yes" or "no"
	P        float64 // the probability behind it
	Reason   string
	Model    string // the model version that answered, as the response reported it
}

// Apply does the math in Go and returns an Outcome. Anything odd goes to a person: a refusal, a missing
// rule, an "unclear" answer, a low probability. It never replaces a missing value with 0 or 1.
func (p Policy) Apply(a Answer, model string) Outcome {
	o := Outcome{Question: a.Name, Action: Review, Model: model}
	r, ok := p[a.Name]
	switch {
	case a.Refused:
		o.Reason = "model refused this question"
	case !ok:
		o.Reason = "no rule for this question"
	case a.Kind == YesNo:
		o.P = a.P
		switch {
		case a.P >= r.YesAbove:
			o.Action, o.Option = Auto, "yes"
		case a.P <= r.NoBelow:
			o.Action, o.Option, o.P = Auto, "no", 1-a.P
		default:
			o.Reason = fmt.Sprintf("p=%.2f is between %.2f and %.2f", a.P, r.NoBelow, r.YesAbove)
		}
	default:
		top, second := topTwo(a.Probs)
		o.Option, o.P = top.key, top.p
		switch {
		case top.key == Unclear:
			o.Reason = "model says unclear"
		case top.p < r.MinProb:
			o.Reason = fmt.Sprintf("top %.2f is under %.2f", top.p, r.MinProb)
		case top.p-second.p < r.MinMargin:
			o.Reason = fmt.Sprintf("margin %.2f is under %.2f", top.p-second.p, r.MinMargin)
		default:
			o.Action = Auto
		}
	}
	slog.Info("decision", "question", o.Question, "action", o.Action, "option", o.Option, "p", o.P, "model", o.Model, "reason", o.Reason)
	return o
}

type kp struct {
	key string
	p   float64
}

func topTwo(m map[string]float64) (kp, kp) {
	all := make([]kp, 0, len(m))
	for k, v := range m {
		all = append(all, kp{k, v})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].p != all[j].p {
			return all[i].p > all[j].p
		}
		return all[i].key < all[j].key
	})
	switch len(all) {
	case 0:
		return kp{}, kp{}
	case 1:
		return all[0], kp{}
	}
	return all[0], all[1]
}
