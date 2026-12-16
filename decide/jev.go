package decide

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// JevPath is the Decisions endpoint on OpenRouter, from OpenRouter's Jev tutorial.
const JevPath = "/api/v1/decisions"

// LocalPath is where Ollama serves the same request shape, from the nimble model page.
const LocalPath = "/v1/systemone"

// LocalModel is the tag pulled with `ollama pull nimble:9b`.
const LocalModel = "nimble:9b"

// JevModel is pinned on purpose: "latest" can change under you and your thresholds with it.
const JevModel = "typesafe/jev-1.13"

// Jev speaks the typed-questions shape that Jev and Ollama's local decision models share.
type Jev struct {
	BaseURL string // https://openrouter.ai for Jev, http://localhost:11434 for Ollama
	Path    string // defaults to JevPath
	APIKey  string
	Model   string // defaults to JevModel
	HTTP    *http.Client
}

// Local points the same client at Ollama. Ollama ignores the key; nothing is sent over the network.
func Local(baseURL, model string) Jev {
	return Jev{BaseURL: baseURL, Path: LocalPath, Model: model, APIKey: "ollama"}
}

type jevQuestion struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
	Criteria     any    `json:"criteria,omitempty"`
}

type jevRequest struct {
	Model     string                 `json:"model"`
	State     string                 `json:"state"`
	Questions map[string]jevQuestion `json:"questions"`
}

type jevAnswer struct {
	Type          string             `json:"type"`
	Choice        string             `json:"choice"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
	Noul          *float64           `json:"noul"`
}

type jevResponse struct {
	Model   string               `json:"model"`
	Answers map[string]jevAnswer `json:"answers"`
}

func (j Jev) Decide(ctx context.Context, text string, qs []Question) (Result, error) {
	req := jevRequest{Model: j.Model, State: text, Questions: map[string]jevQuestion{}}
	if req.Model == "" {
		req.Model = JevModel
	}
	for _, q := range qs {
		if err := q.Validate(); err != nil {
			return Result{}, err
		}
		jq := jevQuestion{Instructions: q.Instructions}
		if q.Kind == YesNo {
			jq.Type = "noul"
		} else {
			jq.Type = "choice"
			criteria := map[string]string{}
			for _, o := range q.Options {
				criteria[o.Key] = o.Description
			}
			jq.Criteria = criteria
		}
		req.Questions[q.Name] = jq
	}
	var resp jevResponse
	path := j.Path
	if path == "" {
		path = JevPath
	}
	if err := postJSON(ctx, j.HTTP, strings.TrimRight(j.BaseURL, "/")+path, j.APIKey, req, &resp); err != nil {
		return Result{}, err
	}
	out := Result{Model: resp.Model, Answers: map[string]Answer{}}
	for _, q := range qs {
		a, ok := resp.Answers[q.Name]
		if !ok {
			return Result{}, fmt.Errorf("response has no answer for %q", q.Name)
		}
		switch q.Kind {
		case YesNo:
			if a.Noul == nil {
				return Result{}, fmt.Errorf("answer %q has no noul value", q.Name)
			}
			out.Answers[q.Name] = Answer{Name: q.Name, Kind: YesNo, P: *a.Noul}
		default:
			out.Answers[q.Name] = Answer{Name: q.Name, Kind: Choice, Choice: a.Choice, Probs: a.Probabilities}
		}
	}
	return out, nil
}

// postJSON is the whole transport: one POST, a bearer token, a JSON body, a status check.
func postJSON(ctx context.Context, hc *http.Client, url, key string, in, out any) error {
	if hc == nil {
		hc = http.DefaultClient
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("decisions request failed: %s: %s", res.Status, strings.TrimSpace(string(data)))
	}
	return json.Unmarshal(data, out)
}
