package postmark

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/lumenlanai/kite/pluginsdk/server"
)

const (
	previewVerifyDKIMTool       = "preview_verify_dkim"
	previewVerifyReturnPathTool = "preview_verify_return_path"
	previewDeleteDomainTool     = "preview_delete_domain"
)

func NewServer(name, version string) (*server.Server, error) {
	return newServer(name, version, send)
}

// send hands a request to the host of the tool call that built it. The host
// adds the account token and returns redirects as they are.
func send(req *http.Request) (*http.Response, error) {
	client := &http.Client{
		Transport: server.Transport(req.Context()),
		Timeout:   60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client.Do(req)
}

func newServer(name, version string, do Requester) (*server.Server, error) {
	connector := postmark{transport{do: do}}
	const (
		noArgs     = `{"type":"object","properties":{},"additionalProperties":false}`
		listArgs   = `{"type":"object","properties":{"kind":{"type":"string","enum":["","mail_domain"],"description":"Resource kind; omit or use mail_domain."},"cursor":{"type":"string","description":"Page number returned as next by the previous list_resources call."}},"additionalProperties":false}`
		domainArgs = `{"type":"object","properties":{"domainId":{"type":"integer","title":"Domain ID","description":"Postmark sending domain ID."}},"required":["domainId"],"additionalProperties":false}`
		deleteArgs = `{"type":"object","properties":{"domainId":{"anyOf":[{"type":"integer"},{"type":"string","pattern":"^[0-9]+$"}],"title":"Domain ID","description":"Postmark sending domain ID, as a positive integer or numeric string."}},"required":["domainId"],"additionalProperties":false}`
		createArgs = `{"type":"object","properties":{"name":{"type":"string","title":"Domain","description":"Sending domain name to create."}},"required":["name"],"additionalProperties":false}`
	)
	tools := []server.Tool{
		{Name: "get_account", InputSchema: json.RawMessage(noArgs), Call: connector.handle},
		{Name: "list_resources", InputSchema: json.RawMessage(listArgs), Call: connector.handle},
		{Name: "get_domain", InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
		{Name: "create_domain", InputSchema: json.RawMessage(createArgs), Call: connector.handle},
		{Name: "verify_dkim", InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
		{Name: "verify_return_path", InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
		{Name: previewVerifyDKIMTool, InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
		{Name: previewVerifyReturnPathTool, InputSchema: json.RawMessage(domainArgs), Call: connector.handle},
		{Name: previewDeleteDomainTool, InputSchema: json.RawMessage(deleteArgs), Call: connector.handle},
		{Name: "delete_domain", InputSchema: json.RawMessage(deleteArgs), Call: connector.handle},
	}
	return server.New(name, version, tools)
}

func (p postmark) handle(ctx context.Context, call server.Call) (server.Result, error) {
	var data json.RawMessage
	var err error
	switch call.Name {
	case previewVerifyDKIMTool:
		data, err = p.previewVerifyDKIM(ctx, call.Arguments)
	case previewVerifyReturnPathTool:
		data, err = p.previewVerifyReturnPath(ctx, call.Arguments)
	case previewDeleteDomainTool:
		data, err = p.previewDeleteDomain(ctx, call.Arguments)
	default:
		data, err = p.Call(ctx, call.Name, call.Arguments, "")
	}
	if err != nil {
		var input *InputFieldError
		var upstream *UpstreamError
		switch {
		case errors.As(err, &input):
			return errorResult("mcp_input_invalid", input.Field), nil
		case errors.Is(err, ErrInput):
			return errorResult("mcp_input_invalid", ""), nil
		case errors.As(err, &upstream):
			if upstream.Status == http.StatusUnauthorized || upstream.Status == http.StatusForbidden {
				return errorResult("ops_permission_denied", ""), nil
			}
			if isPreviewTool(call.Name) && upstream.Status == http.StatusNotFound {
				if _, frozen := call.Meta[server.MetaPreview]; frozen {
					return errorResult("ops_preview_stale", ""), nil
				}
				return errorResult("not_found", ""), nil
			}
			if upstream.Status >= 500 {
				return errorResult("ops_outcome_unknown", ""), nil
			}
		case errors.Is(err, errUncertainOutcome), errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			return errorResult("ops_outcome_unknown", ""), nil
		}
		return errorResult("ops_upstream_rejected", ""), nil
	}
	return textResult(data, string(data)), nil
}

func isPreviewTool(name string) bool {
	switch name {
	case previewVerifyDKIMTool, previewVerifyReturnPathTool, previewDeleteDomainTool:
		return true
	}
	return false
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
