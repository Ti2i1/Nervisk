package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type provider struct {
	endpoint, host, model, key string
	client                     *http.Client
}

func newProvider(endpoint, model, key string) (*provider, error) {
	if endpoint == "" && model == "" && key == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path == "" || u.ForceQuery ||
		strings.TrimSpace(model) == "" || len(model) > 160 || strings.TrimSpace(key) == "" || strings.ContainsAny(key, " \t\r\n") {
		return nil, errors.New("AI needs STEADYNET_AI_URL (HTTPS chat completions URL without credentials or query), STEADYNET_AI_MODEL and STEADYNET_AI_KEY")
	}
	return &provider{endpoint: endpoint, host: u.Host, model: model, key: key, client: &http.Client{
		Timeout:       35 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

const instruction = "You are a read-only network monitoring assistant. Explain this single SteadyNet status snapshot in plain English in under 140 words. Distinguish demo from live data, and disabled or unknown checks from outages. A warning device counts as online. Mention the strongest signal, uncertainty and up to three safe checks in the console. Do not invent causes, identifiers or trends. No commands, links or configuration changes."

func (p *provider) analyze(ctx context.Context, s Summary) (string, error) {
	data, _ := json.Marshal(s)
	body, _ := json.Marshal(map[string]any{
		"model": p.model, "stream": false, "max_tokens": 450,
		"messages": []map[string]string{{"role": "system", "content": instruction}, {"role": "user", "content": string(data)}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", ErrProvider
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return "", ErrProvider
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", ErrProvider
	}
	const maxReply = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	var result struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if err != nil || len(raw) > maxReply || json.Unmarshal(raw, &result) != nil || len(result.Choices) == 0 {
		return "", ErrProvider
	}
	answer := strings.TrimSpace(result.Choices[0].Message.Content)
	if answer == "" || len(answer) > 8000 || strings.Contains(answer, p.key) {
		return "", ErrProvider
	}
	return answer, nil
}
