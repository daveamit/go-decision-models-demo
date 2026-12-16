package decide

import (
	"fmt"
	"net/url"

	"example.com/decisions/mock"
)

// NewProvider builds a provider by name. This repo sends requests only to this machine: the mock
// server for the hosted shapes, or a local Ollama. A non-loopback URL is refused on purpose.
func NewProvider(name, localURL string) (Provider, func(), error) {
	noop := func() {}
	switch name {
	case "mock-jev":
		s := mock.New()
		return Jev{BaseURL: s.URL, APIKey: "mock", HTTP: s.Client()}, s.Close, nil
	case "mock-openai":
		s := mock.New()
		return OpenAI{BaseURL: s.URL, APIKey: "mock", HTTP: s.Client()}, s.Close, nil
	case "local":
		if err := RequireLoopback(localURL); err != nil {
			return nil, noop, err
		}
		return Local(localURL, LocalModel), noop, nil
	}
	return nil, noop, fmt.Errorf("unknown provider %q (mock-jev, mock-openai, local)", name)
}

// RequireLoopback refuses any host that is not this machine.
func RequireLoopback(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return nil
	}
	return fmt.Errorf("%q is not a local address; hosted calls are not enabled in this repo", raw)
}
