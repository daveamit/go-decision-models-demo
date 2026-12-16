package decide

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Case is one known example: the text, and the answer a person says is right.
type Case struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Expect string `json:"expect"`
}

// LoadCases reads JSON lines, one Case per line.
func LoadCases(r io.Reader) ([]Case, error) {
	var out []Case
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var c Case
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		if c.ID == "" || c.Text == "" || c.Expect == "" {
			return nil, fmt.Errorf("line %d: id, text and expect are all required", n)
		}
		out = append(out, c)
	}
	return out, sc.Err()
}

// Report is the one table to look at after every change.
type Report struct {
	Total, Auto, Review  int
	AutoRight, AutoWrong int
	ReviewWouldHaveBeen  int // review cases where the top option was actually right
	Errors               int // requests that failed outright; these also go to a person
	Models               map[string]int
	Wrong                []string // ids of cases acted on automatically and wrong
}

// AutoWrongRate is the number to gate on: of the cases acted on without a person, how many were wrong.
func (r Report) AutoWrongRate() float64 {
	if r.Auto == 0 {
		return 0
	}
	return float64(r.AutoWrong) / float64(r.Auto)
}

func (r Report) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "cases=%d auto=%d review=%d errors=%d\n", r.Total, r.Auto, r.Review, r.Errors)
	fmt.Fprintf(&b, "auto right=%d wrong=%d (wrong rate %.1f%%)\n", r.AutoRight, r.AutoWrong, 100*r.AutoWrongRate())
	fmt.Fprintf(&b, "sent to a person but top option was right: %d\n", r.ReviewWouldHaveBeen)
	models := make([]string, 0, len(r.Models))
	for m, n := range r.Models {
		models = append(models, fmt.Sprintf("%s x%d", m, n))
	}
	sort.Strings(models)
	fmt.Fprintf(&b, "models seen: %s\n", strings.Join(models, ", "))
	if len(r.Wrong) > 0 {
		fmt.Fprintf(&b, "wrong auto ids: %s\n", strings.Join(r.Wrong, " "))
	}
	return b.String()
}

// Gate is the pass/fail rule for cmd/eval. It fails if any request errored (a dead or broken model
// server must not look like a pass) or if the auto-wrong rate is over maxWrong.
func Gate(r Report, maxWrong float64) error {
	if r.Errors > 0 {
		return fmt.Errorf("%d of %d requests failed", r.Errors, r.Total)
	}
	if r.AutoWrongRate() > maxWrong {
		return fmt.Errorf("auto-wrong rate %.1f%% is over %.1f%%", 100*r.AutoWrongRate(), 100*maxWrong)
	}
	return nil
}

// Run asks the question about every case and tallies what the policy would have done.
func Run(ctx context.Context, p Provider, q Question, pol Policy, cases []Case) Report {
	rep := Report{Models: map[string]int{}}
	for _, c := range cases {
		rep.Total++
		res, err := p.Decide(ctx, c.Text, []Question{q})
		if err != nil {
			rep.Errors++
			rep.Review++
			continue
		}
		rep.Models[res.Model]++
		out := pol.Apply(res.Answers[q.Name], res.Model)
		right := out.Option == c.Expect
		if out.Action == Auto {
			rep.Auto++
			if right {
				rep.AutoRight++
			} else {
				rep.AutoWrong++
				rep.Wrong = append(rep.Wrong, c.ID)
			}
			continue
		}
		rep.Review++
		if right {
			rep.ReviewWouldHaveBeen++
		}
	}
	return rep
}
