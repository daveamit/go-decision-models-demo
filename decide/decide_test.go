package decide_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"example.com/decisions/decide"
	"example.com/decisions/lc"
	"example.com/decisions/mock"
)

const kitchen = "We are redoing the kitchen and replacing the roof this spring."

func providers(t *testing.T) map[string]decide.Provider {
	t.Helper()
	s := mock.New()
	t.Cleanup(s.Close)
	return map[string]decide.Provider{
		"jev":    decide.Jev{BaseURL: s.URL, APIKey: "k", HTTP: s.Client()},
		"local":  decide.Local(s.URL, "nimble"),
		"openai": decide.OpenAI{BaseURL: s.URL, APIKey: "k", HTTP: s.Client()},
	}
}

func TestProvidersAgreeOnShape(t *testing.T) {
	for name, p := range providers(t) {
		t.Run(name, func(t *testing.T) {
			res, err := p.Decide(context.Background(), kitchen, []decide.Question{decide.PurposeQuestion(), decide.HardshipQuestion()})
			if err != nil {
				t.Fatal(err)
			}
			if res.Model == "" {
				t.Fatal("response must report which model answered")
			}
			a := res.Answers["purpose"]
			if a.Choice != "home_improvement" || len(a.Probs) != 15 {
				t.Fatalf("purpose = %q with %d probabilities", a.Choice, len(a.Probs))
			}
			if res.Answers["is_hardship"].P >= 0.3 {
				t.Fatalf("hardship p = %v", res.Answers["is_hardship"].P)
			}
		})
	}
}

func TestJevPinsModelAndOpenAIOnlyOne(t *testing.T) {
	ps := providers(t)
	res, err := ps["jev"].Decide(context.Background(), kitchen, []decide.Question{decide.PurposeQuestion()})
	if err != nil || !strings.HasPrefix(res.Model, decide.JevModel) {
		t.Fatalf("model %q err %v: want a snapshot of the pinned model", res.Model, err)
	}
	s := mock.New()
	defer s.Close()
	bad := decide.OpenAI{BaseURL: s.URL, APIKey: "k", HTTP: s.Client()}
	if _, err := bad.Decide(context.Background(), "", []decide.Question{decide.PurposeQuestion()}); err == nil {
		t.Fatal("empty input should be rejected by the server")
	}
}

func TestQuestionValidation(t *testing.T) {
	q := decide.PurposeQuestion()
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	noUnclear := q
	noUnclear.Options = q.Options[:len(q.Options)-1]
	if err := noUnclear.Validate(); err == nil {
		t.Fatal("a choice without an unclear option must be rejected")
	}
	noDesc := decide.Question{Name: "x", Kind: decide.Choice, Instructions: "i", Options: []decide.Option{{"a", ""}, {decide.Unclear, "u"}}}
	if err := noDesc.Validate(); err == nil {
		t.Fatal("an option without a description must be rejected")
	}
}

func TestRulesRouteToAPerson(t *testing.T) {
	pol := decide.DefaultPolicy()
	cases := []struct {
		name string
		a    decide.Answer
		want decide.Action
	}{
		{"clear", decide.Answer{Name: "purpose", Kind: decide.Choice, Probs: map[string]float64{"car": 0.95, "other": 0.05}}, decide.Auto},
		{"low", decide.Answer{Name: "purpose", Kind: decide.Choice, Probs: map[string]float64{"car": 0.5, "other": 0.5}}, decide.Review},
		{"close second", decide.Answer{Name: "purpose", Kind: decide.Choice, Probs: map[string]float64{"car": 0.62, "other": 0.36, "x": 0.02}}, decide.Review},
		{"unclear wins", decide.Answer{Name: "purpose", Kind: decide.Choice, Probs: map[string]float64{decide.Unclear: 0.97, "car": 0.03}}, decide.Review},
		{"refused", decide.Answer{Name: "purpose", Kind: decide.Choice, Refused: true}, decide.Review},
		{"no rule", decide.Answer{Name: "other_question", Kind: decide.YesNo, P: 0.99}, decide.Review},
		{"yes", decide.Answer{Name: "is_hardship", Kind: decide.YesNo, P: 0.9}, decide.Auto},
		{"no", decide.Answer{Name: "is_hardship", Kind: decide.YesNo, P: 0.1}, decide.Auto},
		{"middle", decide.Answer{Name: "is_hardship", Kind: decide.YesNo, P: 0.5}, decide.Review},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := pol.Apply(c.a, "m-1").Action; got != c.want {
				t.Fatalf("got %s want %s", got, c.want)
			}
		})
	}
	if out := pol.Apply(cases[0].a, "m-1"); out.Model != "m-1" {
		t.Fatal("outcome must carry the model version")
	}
}

type fake struct{ answers map[string]decide.Answer }

func (f fake) Decide(_ context.Context, text string, _ []decide.Question) (decide.Result, error) {
	if text == "boom" {
		return decide.Result{}, errors.New("down")
	}
	return decide.Result{Model: "fake-1", Answers: map[string]decide.Answer{"purpose": f.answers[text]}}, nil
}

func TestEvalRunnerCounts(t *testing.T) {
	sure := func(k string) decide.Answer {
		return decide.Answer{Name: "purpose", Kind: decide.Choice, Probs: map[string]float64{k: 0.97, "other": 0.03}}
	}
	f := fake{map[string]decide.Answer{
		"a": sure("car"),                                                                                 // auto, right
		"b": sure("car"),                                                                                 // auto, wrong (expected medical)
		"c": {Name: "purpose", Kind: decide.Choice, Probs: map[string]float64{"car": 0.5, "other": 0.5}}, // review, top was right
	}}
	cases := []decide.Case{{"1", "a", "car"}, {"2", "b", "medical"}, {"3", "c", "car"}, {"4", "boom", "car"}}
	rep := decide.Run(context.Background(), f, decide.PurposeQuestion(), decide.DefaultPolicy(), cases)
	if rep.Auto != 2 || rep.AutoRight != 1 || rep.AutoWrong != 1 || rep.Review != 2 || rep.Errors != 1 || rep.ReviewWouldHaveBeen != 1 {
		t.Fatalf("%+v", rep)
	}
	if rep.AutoWrongRate() != 0.5 || rep.Models["fake-1"] != 3 {
		t.Fatalf("rate %v models %v", rep.AutoWrongRate(), rep.Models)
	}
}

func TestKnownCasesFile(t *testing.T) {
	f, err := os.Open("../testdata/cases.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cs, err := decide.LoadCases(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) < 20 {
		t.Fatalf("only %d cases; keep at least 20", len(cs))
	}
	p, closeFn, err := decide.NewProvider("mock-jev", "")
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	rep := decide.Run(context.Background(), p, decide.PurposeQuestion(), decide.DefaultPolicy(), cs)
	if rep.Errors != 0 || rep.Total != len(cs) {
		t.Fatalf("%+v", rep)
	}
}

func TestOnlyLoopbackIsAllowed(t *testing.T) {
	for _, u := range []string{"https://openrouter.ai", "https://api.openai.com", "http://example.com:11434"} {
		if _, _, err := decide.NewProvider("local", u); err == nil {
			t.Fatalf("%s should be refused", u)
		}
	}
	if _, _, err := decide.NewProvider("local", "http://localhost:11434"); err != nil {
		t.Fatal(err)
	}
}

func TestLoaderReadsColumnsAndRejectsBadRows(t *testing.T) {
	good := "id,issue_d,revenue,dti_n,loan_amnt,fico_n,experience_c,emp_length,purpose,home_ownership_n,addr_state,zip_code,Default,title,desc\n" +
		"1,Dec-2015,55000.0,5.91,3600,677.0,1,10+ years,car,MORTGAGE,PA,190xx,1,Car,\"New truck, for work\"\n"
	var got []lc.Loan
	if err := lc.Read(strings.NewReader(good), func(l lc.Loan) error { got = append(got, l); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].IssueYr != 2015 || !got[0].Default || got[0].EmpYrs != 10 || got[0].Text() != "Car. New truck, for work" {
		t.Fatalf("%+v", got)
	}
	if err := lc.Read(strings.NewReader("id,issue_d\n1,Dec-2015\n"), func(lc.Loan) error { return nil }); err == nil {
		t.Fatal("missing columns must be an error")
	}
	bad := strings.Replace(good, "55000.0", "abc", 1)
	if err := lc.Read(strings.NewReader(bad), func(lc.Loan) error { return nil }); err == nil {
		t.Fatal("a bad number must be an error, not skipped")
	}
}

func TestGateFailsOnErrorsAndWrongRate(t *testing.T) {
	tests := []struct {
		name    string
		rep     decide.Report
		wantErr bool
	}{
		{"clean", decide.Report{Total: 10, Auto: 10, AutoRight: 10}, false},
		{"one request errored", decide.Report{Total: 10, Auto: 9, AutoRight: 9, Review: 1, Errors: 1}, true},
		{"all requests errored", decide.Report{Total: 4, Review: 4, Errors: 4}, true},
		{"wrong rate over limit", decide.Report{Total: 10, Auto: 10, AutoRight: 8, AutoWrong: 2}, true},
		{"wrong rate at limit", decide.Report{Total: 20, Auto: 20, AutoRight: 19, AutoWrong: 1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := decide.Gate(tt.rep, 0.05)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Gate() = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDeadModelServerFailsTheGate(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer dead.Close()
	p := decide.Local(dead.URL, decide.LocalModel)
	p.HTTP = dead.Client()
	cases := []decide.Case{{"1", "a", "car"}, {"2", "b", "car"}}
	rep := decide.Run(context.Background(), p, decide.PurposeQuestion(), decide.DefaultPolicy(), cases)
	if rep.Errors != 2 {
		t.Fatalf("errors = %d, want 2: %+v", rep.Errors, rep)
	}
	if err := decide.Gate(rep, 0.05); err == nil {
		t.Fatal("a dead model server must fail the gate")
	}
}

func TestJevPathIsV1(t *testing.T) {
	if decide.JevPath != "/api/v1/decisions" {
		t.Fatalf("JevPath = %q", decide.JevPath)
	}
}
