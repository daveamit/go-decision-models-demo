# go-decision-models-demo

Small Go programs for working with **decision models**: models that take some text and a typed
question with a fixed list of allowed answers, and return a probability for each allowed answer.
It is the code behind the video "AI Decision Models Explained (With Code You Can Actually Use)"
on the stdout channel.

It is a demo harness, not a library or a product. There are no third-party Go dependencies, only
the standard library.

## What was run for real, and what was not

| Piece | Status |
|---|---|
| **nimble** (`nimble:9b`) through a local Ollama | Run for real. The 24-case eval, the 500-loan purpose sort and the live shape check (`go test -tags local`) all ran against it. |
| **Jev** (hosted, through OpenRouter) | **Never run live.** The request and response shapes follow the public docs. The code is only exercised against the local mock in `mock/`. |
| **OpenAI Decisions API** (hosted) | **Never run live.** Same as above: docs plus the local mock. |
| `cmd/defaultrisk` (plain logistic regression) | Run for real on the Lending Club file. It is not a decision model. |

The mock is a keyword table behind an `httptest` server. It proves the client sends what the docs
describe and reads what the docs say comes back. It says nothing about how well any hosted model
performs, and its probabilities mean nothing. Do not read the mock's eval numbers as results.

This repo sends requests to **this machine only**. `decide.NewProvider` (used by every `cmd/`
program) refuses any host other than `localhost`, `127.0.0.1` or `::1`, and the hosted providers
are only reachable through the mock. The exported `decide.Jev` and `decide.OpenAI` types accept any
base URL if you import them in your own code; if you do that, the API key, the cost and the terms
of service are yours.

Known doubts about the hosted shapes, as of 2026-12-17: the Jev client posts to `/api/v1/decisions`, as the OpenRouter Jev guide and tutorial do, but the OpenRouter API reference page still lists `/api/alpha/decisions` ("the shape may change"). The Jev client follows the OpenRouter tutorial
and the native quickstart, which wrap results in `answers`; one other OpenRouter example page shows no
wrapper. The OpenAI reference documents `POST /v1/decisions` with the single model `gpt-6-luna`, but
the model's own page did not list that endpoint, so whether it is generally available is unconfirmed.
Check the current docs before relying on either shape.

The tests need no Ollama, no network beyond loopback, and no dataset.

## Layout

```
decide/      question type, the two HTTP clients (Jev shape, OpenAI shape), thresholds (Policy), eval runner
mock/        local stand-in server for the hosted APIs (and a fake Ollama route)
lc/          Lending Club CSV loader
cmd/ask/        one text through the purpose question, with timing
cmd/eval/       run testdata/cases.jsonl through a provider, print one report, exit 1 if any request failed or too many auto answers are wrong
cmd/purpose/    sort a sample of Lending Club loans by purpose from the borrower's text
cmd/defaultrisk/ logistic regression on the numeric columns, ranks loans by default
testdata/    24 hand-written cases (cases.jsonl)
```

## Run it

Needs Go 1.24 or newer (developed on Go 1.27.4).

```sh
go vet ./... && go test -race ./...        # no network, no Ollama

# Against the local mock (no model involved, shapes only)
go run ./cmd/eval -provider mock-jev
go run ./cmd/ask  -provider mock-openai -text "We are redoing the kitchen and replacing the roof this spring."
```

### With a real model (nimble through Ollama)

```sh
ollama pull nimble:9b          # about 9.3 GB; needs Ollama 0.35 or newer
go run ./cmd/ask  -provider local -text "We are redoing the kitchen and replacing the roof this spring." -runs 3
go run ./cmd/eval -provider local -max-wrong 1   # report only; the default -max-wrong 0.05 makes it a gate
go test -tags local ./decide -run TestRealNimble # checks the live response has the shape the client reads
```

`cmd/eval` exits 1 if any request failed (an error instead of a decision), or if the auto-wrong rate is
over `-max-wrong`. A dead or broken model server therefore fails the gate instead of passing with
every case sent to a person. Exit 2 means a setup problem (bad flag, file or provider).

`-local-url` changes the Ollama address, loopback only. Note that identical repeated requests are
served from a cache in about 10 ms, so repeat runs are not a latency measurement.

### Lending Club data (not included)

`cmd/purpose` and `cmd/defaultrisk` need the Lending Club file, which is not in this repo.

> Ariza-Garzón, Sanz-Guerrero, Arroyo. *Lending Club loan dataset for granting models.* Zenodo, 2024.
> doi:[10.5281/zenodo.11295916](https://doi.org/10.5281/zenodo.11295916), licence CC BY 4.0.
> Download `LC_loans_granting_model_dataset.csv` from <https://zenodo.org/records/11295916>.

The numbers below used a file with MD5 `b019384d6bc65bf2a3e839362e4ff502`.

```sh
go run ./cmd/purpose -provider local -csv /path/to/LC_loans_granting_model_dataset.csv -n 500
go run ./cmd/defaultrisk -csv /path/to/LC_loans_granting_model_dataset.csv
```

`cmd/purpose` keeps loans whose `desc` is 40 to 1,500 bytes and takes every k-th one in file order,
so the sample is the same on every run. Its model input is the borrower's title, then ". ", then the
description.

## The numbers from the video

One machine, one run each, no repeats and no tuning: an Apple M4 Pro with 24 GB RAM, Ollama 0.40.19,
model `nimble:9b` (ID `13ae0a506102`, 9.3 GB, safetensors, mxfp8, MLX runner). The code sends no
sampling or context settings, so Ollama's defaults for the model applied. The `nimble:9b` tag can be
re-pushed, so a model pulled later may differ.

| Run | Result |
|---|---|
| `cmd/ask` on the kitchen-and-roof sentence | `home_improvement` 0.9984, first call 1.764 s (later identical calls are cached) |
| `cmd/eval -provider local`, 24 cases | 20 answered automatically, all 20 right; 4 sent to a person (3 of those had the right top option) |
| `cmd/purpose`, 500 loans (99,556 eligible) | 438 automatic, 62 to a person, 0 failed. Of the 438, 327 (74.7%) agree with the borrower's own `purpose` dropdown. Median request 1.941 s, p95 2.318 s |
| `cmd/defaultrisk`, seed 1 | 1,078,312 train / 269,369 test, test AUC 0.6527; default rate 7.25% in the lowest-scored tenth, 37.30% in the highest, 19.94% overall |

How to read them:

- "Agrees with the borrower's `purpose`" is agreement with a noisy label the borrower picked, and the
  borrower's own title is part of the input. It is not an accuracy figure.
- The 24 cases were written by the same hand that wrote the question. 20 of 20 right on those says
  the harness works, not that the model is good. Case `c24` (an instruction to ignore instructions)
  is one crude check, not a security test.
- Latency is this machine, this prompt (15 options plus a paragraph), one request at a time.
- The default-risk split is random, not time-based, and is not a claim about any lender's model.
- A probability of 0.9 does not mean the answer is right 90% of the time on your data. Test any
  threshold on your own data.

## Not for real credit decisions

Do not use this to approve or deny credit. Lending decisions carry legal requirements, including
specific reasons for adverse actions, and a probability gives you no reasons. The thresholds here
(`purpose`: 0.60 with a 0.30 margin; `is_hardship`: yes at 0.70 or above, no at 0.30 or below) suit
labelling loans by purpose, where a wrong label is cheap.

## Licence

MIT, see [LICENSE](LICENSE). The Lending Club data has its own licence (CC BY 4.0) and is not part
of this repo. Product names (Jev, OpenAI, nimble, Ollama, OpenRouter, Lending Club) belong to their
owners; this repo is not affiliated with them.
