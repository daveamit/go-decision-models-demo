package decide

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// OpenAIPath and OpenAIModel come from the Create a decision reference: POST /v1/decisions, one supported model.
const (
	OpenAIPath  = "/v1/decisions"
	OpenAIModel = "gpt-6-luna"
)

type OpenAI struct {
	BaseURL string // e.g. https://api.openai.com
	APIKey  string
	HTTP    *http.Client
}

type oaChoice struct {
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

type oaQuestion struct {
	Type         string     `json:"type"`
	Name         string     `json:"name"`
	Instructions string     `json:"instructions"`
	Choices      []oaChoice `json:"choices,omitempty"`
}

type oaRequest struct {
	Model     string       `json:"model"`
	Input     string       `json:"input"`
	Questions []oaQuestion `json:"questions"`
}

type oaProb struct {
	Value       string  `json:"value"`
	Probability float64 `json:"probability"`
}

type oaAnswer struct {
	Type          string   `json:"type"`
	Name          string   `json:"name"`
	Choice        string   `json:"choice"`
	Confidence    float64  `json:"confidence"`
	Probabilities []oaProb `json:"probabilities"`
	Probability   float64  `json:"probability"`
}

type oaResponse struct {
	Model   string     `json:"model"`
	Answers []oaAnswer `json:"answers"`
}

func (o OpenAI) Decide(ctx context.Context, text string, qs []Question) (Result, error) {
	req := oaRequest{Model: OpenAIModel, Input: text}
	for _, q := range qs {
		if err := q.Validate(); err != nil {
			return Result{}, err
		}
		oq := oaQuestion{Name: q.Name, Instructions: q.Instructions}
		if q.Kind == YesNo {
			oq.Type = "predicate"
		} else {
			oq.Type = "choice"
			for _, c := range q.Options {
				oq.Choices = append(oq.Choices, oaChoice{Value: c.Key, Description: c.Description})
			}
		}
		req.Questions = append(req.Questions, oq)
	}
	var resp oaResponse
	if err := postJSON(ctx, o.HTTP, strings.TrimRight(o.BaseURL, "/")+OpenAIPath, o.APIKey, req, &resp); err != nil {
		return Result{}, err
	}
	// Answers come back in question order. Match by position, then check the name.
	if len(resp.Answers) != len(qs) {
		return Result{}, fmt.Errorf("got %d answers for %d questions", len(resp.Answers), len(qs))
	}
	out := Result{Model: resp.Model, Answers: map[string]Answer{}}
	for i, q := range qs {
		a := resp.Answers[i]
		if a.Name != q.Name {
			return Result{}, fmt.Errorf("answer %d is %q, expected %q", i, a.Name, q.Name)
		}
		switch a.Type {
		case "refusal":
			out.Answers[q.Name] = Answer{Name: q.Name, Kind: q.Kind, Refused: true}
		case "predicate":
			out.Answers[q.Name] = Answer{Name: q.Name, Kind: YesNo, P: a.Probability}
		case "choice":
			probs := map[string]float64{}
			for _, p := range a.Probabilities {
				probs[p.Value] = p.Probability
			}
			out.Answers[q.Name] = Answer{Name: q.Name, Kind: Choice, Choice: a.Choice, Probs: probs}
		default:
			return Result{}, fmt.Errorf("answer %q has unexpected type %q", q.Name, a.Type)
		}
	}
	return out, nil
}
