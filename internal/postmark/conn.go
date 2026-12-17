package postmark

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

const apiHost = "api.postmarkapp.com"

type OpsCredential struct{ token []byte }

func redactJSON(data []byte, credential *OpsCredential) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return nil, errUncertainOutcome
	}
	return json.Marshal(redact(value, false, credential.token))
}

type Requester func(*http.Request) (*http.Response, error)

type UpstreamError struct {
	Status     int
	VendorCode string
	Reason     string
}

func (e *UpstreamError) Error() string {
	return "ops upstream status " + strconv.Itoa(e.Status)
}

var (
	errUncertainOutcome = errors.New("could not confirm ops upstream outcome")
	errBadReply         = errors.New("invalid ops upstream response")
	ErrInput            = errors.New("mcp_input_invalid")
	ErrUnknownTool      = errors.New("mcp_tool_unknown")
)

const responseLimit = 1 << 20

type transport struct {
	do Requester
}

func (tr transport) request(req *http.Request, credential *OpsCredential) (int, []byte, error) {
	if req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Hostname() != apiHost {
		return 0, nil, ErrInput
	}
	resp, err := tr.do(req)
	if err != nil {
		// Transport errors may include details from the original request.
		return 0, nil, errUncertainOutcome
	}
	defer resp.Body.Close()
	status := resp.StatusCode
	success := status >= 200 && status < 300
	body, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit+1))
	defer clear(body)
	if err != nil || len(body) > responseLimit {
		if !success {
			return status, []byte("{}"), nil
		}
		return status, nil, errUncertainOutcome
	}
	if status == http.StatusNoContent || status == http.StatusResetContent {
		return status, []byte("{}"), nil
	}
	clean, err := redactJSON(body, credential)
	if err != nil && !success {
		return status, []byte("{}"), nil
	}
	return status, clean, err
}

func decodeArgs(raw json.RawMessage, dest any) error {
	if len(raw) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return ErrInput
	}
	return nil
}

func nextPage(cursor string) (int, error) {
	if cursor == "" {
		return 1, nil
	}
	page, err := strconv.Atoi(cursor)
	if err != nil || page <= 0 || page > 10000 {
		return 0, ErrInput
	}
	return page, nil
}

func tokenRequest(ctx context.Context, method, endpoint string, body []byte, cred *OpsCredential) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, ErrInput
	}
	req.Header.Set("X-Postmark-Account-Token", string(cred.token))
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}
