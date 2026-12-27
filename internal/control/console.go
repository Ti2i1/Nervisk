package control

import (
	"context"
	"errors"
	"strings"
)

// Console exposes the UI's exact routes to the embedded webview. The
// native administrative API, ticket issuer and private descriptor are never
// available to JavaScript, even when the user has write access.
func (c *Client) Console(ctx context.Context, method, route, body string) (string, error) {
	path, _, _ := strings.Cut(route, "?")
	methodAllowed := ""
	switch path {
	case "health", "state", "history", "audit", "integrations", "trend", "events", "flows", "flow-history", "report":
		methodAllowed = "GET"
	case "targets", "remove", "analyze", "watch", "watch/check", "ack", "threshold", "maintenance":
		methodAllowed = "POST"
	}
	if methodAllowed == "" || method != methodAllowed {
		return "", errors.New("unsupported console action")
	}
	result, err := c.Do(ctx, method, route, []byte(body))
	return string(result), err
}
