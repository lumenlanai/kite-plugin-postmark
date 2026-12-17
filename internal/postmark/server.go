package postmark

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/lumenlanai/kite/pluginsdk/server"
)

func NewServer(name, version string) (*server.Server, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxResponseHeaderBytes = 64 << 10
	client := &http.Client{
		Transport: transport,
		Timeout:   60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return newServer(name, version, client.Do)
}

func newServer(name, version string, do Requester) (*server.Server, error) {
	connector := postmark{transport{do: do}}
	const (
		noArgs     = `{"type":"object","properties":{},"additionalProperties":false}`
		listArgs   = `{"type":"object","properties":{"kind":{"type":"string","enum":["","mail_domain"]},"cursor":{"type":"string"}},"additionalProperties":false}`
		domainArgs = `{"type":"object","properties":{"domainId":{"type":"integer"}},"required":["domainId"],"additionalProperties":false}`
		createArgs = `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"],"additionalProperties":false}`
	)
	tools := []server.Tool{
		{Name: "get_account", InputSchema: json.RawMessage(noArgs), Call: connector.handle},
		{Name: "list_resources", InputSchema: json.RawMessage(listArgs), Call: connector.handle},
		{Name: "get_domain", InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
		{Name: "create_domain", InputSchema: json.RawMessage(createArgs), Call: connector.handle},
		{Name: "verify_dkim", InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
		{Name: "verify_return_path", InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
		{Name: "delete_domain", InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
	}
	return server.New(name, version, tools)
}

func (p postmark) handle(ctx context.Context, call server.Call) (server.Result, error) {
	var credentials struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(call.Meta[server.MetaCredentials], &credentials) != nil || credentials.Token == "" {
		return errorResult("ops_permission_denied", ""), nil
	}
	cred := OpsCredential{token: []byte(credentials.Token)}
	defer clear(cred.token)
	data, err := p.Call(ctx, &cred, call.Name, call.Arguments, "")
	if err != nil {
		var input *InputFieldError
		var upstream *UpstreamError
		switch {
		case errors.As(err, &input):
			return errorResult("mcp_input_invalid", input.Field), nil
		case errors.Is(err, ErrInput):
			return errorResult("mcp_input_invalid", ""), nil
		case errors.As(err, &upstream) && (upstream.Status == http.StatusUnauthorized || upstream.Status == http.StatusForbidden):
			return errorResult("ops_permission_denied", ""), nil
		default:
			return errorResult("ops_upstream_rejected", ""), nil
		}
	}
	return textResult(data, string(data)), nil
}

func errorResult(code, field string) server.Result {
	detail := struct {
		Code  string `json:"code"`
		Field string `json:"field,omitempty"`
	}{code, field}
	result := textResult(detail, code)
	result.IsError = true
	return result
}

func textResult(data any, text string) server.Result {
	content, _ := json.Marshal(map[string]string{"type": "text", "text": text})
	return server.Result{Content: []json.RawMessage{content}, StructuredContent: data}
}
