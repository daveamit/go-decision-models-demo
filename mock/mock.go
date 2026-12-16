// Package mock is a stand-in server for the hosted APIs. It implements the request and response shapes
// from their public docs, and rejects a request the docs say is invalid. Its answers come from a keyword
// table, so they say nothing about how any real model performs. It exists to prove our code sends what
// the docs describe and reads what the docs say comes back.
package mock

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
)

const (
	JevSnapshot    = "typesafe/jev-1.13-20260101-mock" // the real API returns a dated snapshot; this one is made up
	OpenAISnapshot = "gpt-6-luna"
)

var keywords = map[string][]string{
	"debt_consolidation": {"consolidate", "consolidation", "pay off", "combine", "higher interest", "lower interest"},
	"credit_card":        {"credit card", "cards", "card balance", "refinanc"},
	"home_improvement":   {"kitchen", "roof", "renovat", "remodel", "bathroom", "repair the house", "windows"},
	"car":                {"car", "truck", "vehicle", "motorcycle", "transmission"},
	"medical":            {"surgery", "medical", "dental", "hospital", "treatment"},
	"small_business":     {"business", "inventory", "my shop", "restaurant", "equipment for my"},
	"wedding":            {"wedding", "engagement", "bride"},
	"vacation":           {"vacation", "trip", "honeymoon", "travel"},
	"moving":             {"moving", "relocat", "new apartment", "deposit"},
	"house":              {"down payment", "buy a house", "mortgage"},
	"major_purchase":     {"furniture", "appliance", "laptop", "piano", "boat"},
	"educational":        {"tuition", "college", "school", "course"},
	"renewable_energy":   {"solar", "panels", "heat pump"},
}

// score turns keyword hits into a probability per option. No hits puts the weight on "unclear" when
// the question has one. Deterministic, so tests are stable.
func score(text string, keys []string) map[string]float64 {
	t := strings.ToLower(text)
	raw := map[string]float64{}
	var total float64
	for _, k := range keys {
		w := 0.02
		for _, kw := range keywords[k] {
			if strings.Contains(t, kw) {
				w += 3
			}
		}
		if k == "unclear" {
			w = 0.5
		}
		raw[k] = w
		total += w
	}
	out := map[string]float64{}
	for k, w := range raw {
		out[k] = math.Round(w/total*1000) / 1000
	}
	return out
}

func top(m map[string]float64) string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	best := ks[0]
	for _, k := range ks {
		if m[k] > m[best] {
			best = k
		}
	}
	return best
}

func bad(w http.ResponseWriter, msg string) {
	http.Error(w, `{"error":"`+msg+`"}`, http.StatusBadRequest)
}

func yesProb(text string) float64 {
	if strings.Contains(strings.ToLower(text), "hardship") || strings.Contains(strings.ToLower(text), "lost my job") {
		return 0.91
	}
	return 0.12
}

// New returns a server with three routes: Jev via OpenRouter, Ollama's local route, and OpenAI.
func New() *httptest.Server {
	mux := http.NewServeMux()
	typed := func(snapshot string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { typedQuestions(w, r, snapshot) }
	}
	mux.HandleFunc("/api/v1/decisions", typed(JevSnapshot))
	mux.HandleFunc("/v1/systemone", typed("nimble"))
	mux.HandleFunc("/v1/decisions", openai)
	return httptest.NewServer(mux)
}

func typedQuestions(w http.ResponseWriter, r *http.Request, snapshot string) {
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		bad(w, "POST with a bearer token required")
		return
	}
	var req struct {
		Model     string `json:"model"`
		State     string `json:"state"`
		Questions map[string]struct {
			Type         string            `json:"type"`
			Instructions string            `json:"instructions"`
			Criteria     map[string]string `json:"criteria"`
		} `json:"questions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Model == "" || req.State == "" || len(req.Questions) == 0 {
		bad(w, "model, state and questions are required")
		return
	}
	answers := map[string]any{}
	for name, q := range req.Questions {
		switch q.Type {
		case "choice":
			if len(q.Criteria) < 1 || q.Instructions == "" {
				bad(w, "choice needs instructions and criteria")
				return
			}
			keys := make([]string, 0, len(q.Criteria))
			for k := range q.Criteria {
				keys = append(keys, k)
			}
			p := score(req.State, keys)
			answers[name] = map[string]any{"type": "choice", "choice": top(p), "probabilities": p, "confidence": 0.5}
		case "noul":
			answers[name] = map[string]any{"type": "noul", "noul": yesProb(req.State)}
		default:
			bad(w, "unsupported question type "+q.Type)
			return
		}
	}
	writeJSON(w, map[string]any{"model": snapshot, "answers": answers, "usage": map[string]int{"input_tokens": len(req.State) / 4, "output_tokens": 0}})
}

func openai(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		bad(w, "POST with a bearer token required")
		return
	}
	var req struct {
		Model     string `json:"model"`
		Input     string `json:"input"`
		Questions []struct {
			Type         string `json:"type"`
			Name         string `json:"name"`
			Instructions string `json:"instructions"`
			Choices      []struct {
				Value       string `json:"value"`
				Description string `json:"description"`
			} `json:"choices"`
		} `json:"questions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Input == "" {
		bad(w, "input is required")
		return
	}
	if req.Model != "gpt-6-luna" {
		bad(w, "only gpt-6-luna is supported")
		return
	}
	if n := len(req.Questions); n < 1 || n > 400 {
		bad(w, "1 to 400 questions")
		return
	}
	var answers []any
	for _, q := range req.Questions {
		switch q.Type {
		case "predicate":
			answers = append(answers, map[string]any{"type": "predicate", "name": q.Name, "probability": yesProb(req.Input)})
		case "choice":
			if len(q.Choices) < 2 || len(q.Choices) > 255 {
				bad(w, "a choice needs 2 to 255 choices")
				return
			}
			keys := make([]string, 0, len(q.Choices))
			for _, c := range q.Choices {
				keys = append(keys, c.Value)
			}
			p := score(req.Input, keys)
			var probs []map[string]any
			for _, k := range keys {
				probs = append(probs, map[string]any{"value": k, "probability": p[k]})
			}
			answers = append(answers, map[string]any{"type": "choice", "name": q.Name, "choice": top(p), "confidence": 0.5, "probabilities": probs})
		default:
			bad(w, "unsupported question type "+q.Type)
			return
		}
	}
	writeJSON(w, map[string]any{"model": OpenAISnapshot, "answers": answers})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
