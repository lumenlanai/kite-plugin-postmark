package postmark

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

type postmark struct{ transport }

type InputFieldError struct{ Field string }

func (e *InputFieldError) Error() string { return ErrInput.Error() }
func (e *InputFieldError) Unwrap() error { return ErrInput }

type postmarkResource struct {
	ID                 int64  `json:"ID"`
	Name               string `json:"Name"`
	SPFVerified        bool   `json:"SPFVerified"`
	DKIMVerified       bool   `json:"DKIMVerified"`
	ReturnPathVerified bool   `json:"ReturnPathDomainVerified"`
}

type postmarkDomain struct {
	postmarkResource
	DKIMHost              string       `json:"DKIMHost"`
	DKIMTextValue         string       `json:"DKIMTextValue"`
	DKIMPendingHost       string       `json:"DKIMPendingHost"`
	DKIMPendingTextValue  string       `json:"DKIMPendingTextValue"`
	ReturnPathDomain      string       `json:"ReturnPathDomain"`
	ReturnPathDomainCNAME string       `json:"ReturnPathDomainCNAMEValue"`
	Created               []OpsCreated `json:"created,omitempty"`
}

func (p postmark) Call(ctx context.Context, tool string, args json.RawMessage, _ string) (json.RawMessage, error) {
	if tool == "list_resources" {
		var input struct {
			Kind   json.RawMessage `json:"kind"`
			Cursor json.RawMessage `json:"cursor"`
		}
		if err := decodeArgs(args, &input); err != nil {
			return nil, err
		}
		var kind, cursor string
		if len(input.Kind) != 0 && (input.Kind[0] != '"' || json.Unmarshal(input.Kind, &kind) != nil) {
			return nil, &InputFieldError{Field: "kind"}
		}
		if len(input.Cursor) != 0 && (input.Cursor[0] != '"' || json.Unmarshal(input.Cursor, &cursor) != nil) {
			return nil, &InputFieldError{Field: "cursor"}
		}
		return p.resources(ctx, kind, cursor)
	}
	var input struct {
		DomainID json.RawMessage `json:"domainId"`
		Name     string          `json:"name"`
		Kind     string          `json:"kind"`
		Cursor   string          `json:"cursor"`
	}
	if err := decodeArgs(args, &input); err != nil {
		return nil, err
	}
	var domainID int64
	if tool == "delete_domain" {
		var err error
		domainID, err = deleteDomainID(input.DomainID)
		if err != nil {
			return nil, err
		}
	} else if len(input.DomainID) != 0 && json.Unmarshal(input.DomainID, &domainID) != nil {
		return nil, ErrInput
	}
	if tool == "get_account" {
		var response struct {
			Total   int                `json:"TotalCount"`
			Domains []postmarkResource `json:"Domains"`
		}
		err := p.json(ctx, http.MethodGet, "/domains?count=1&offset=0", nil, &response)
		if err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"domains": response.Total, "verification": response.Domains})
	}
	method, path := http.MethodGet, "/domains"
	var body []byte
	if tool == "create_domain" {
		if input.Name == "" {
			return nil, &InputFieldError{Field: "name"}
		}
		method = http.MethodPost
		body, _ = json.Marshal(map[string]string{"Name": input.Name})
	} else {
		if domainID <= 0 {
			return nil, &InputFieldError{Field: "domainId"}
		}
		path = domainPath(domainID)
		switch tool {
		case "get_domain":
		case "verify_dkim":
			method, path = http.MethodPut, path+"/verifyDkim"
		case "verify_return_path":
			method, path = http.MethodPut, path+"/verifyReturnPath"
		case "delete_domain":
			method = http.MethodDelete
		default:
			return nil, ErrUnknownTool
		}
	}
	var result postmarkDomain
	if err := p.json(ctx, method, path, body, &result); err != nil {
		return nil, err
	}
	if method == http.MethodDelete {
		return json.Marshal(map[string]int64{"id": domainID})
	}
	if tool == "create_domain" {
		if result.ID <= 0 {
			return nil, errUncertainOutcome
		}
		result.Created = []OpsCreated{{Kind: "mail_domain", ID: strconv.FormatInt(result.ID, 10)}}
	}
	return json.Marshal(result)
}

func (p postmark) previewDeleteDomain(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	var input struct {
		DomainID json.RawMessage `json:"domainId"`
	}
	if err := decodeArgs(args, &input); err != nil {
		return nil, err
	}
	domainID, err := deleteDomainID(input.DomainID)
	if err != nil {
		return nil, err
	}
	var target postmarkResource
	if err := p.json(ctx, http.MethodGet, domainPath(domainID), nil, &target); err != nil {
		return nil, err
	}
	if target.ID != domainID || strings.TrimSpace(target.Name) == "" {
		return nil, errBadReply
	}
	return json.Marshal(map[string]any{
		"summary": map[string]string{"zh": "删除发信域名", "en": "Delete sending domain"},
		"lines":   []map[string]string{},
		"deletes": []map[string]string{{"kind": "mail_domain", "id": strconv.FormatInt(target.ID, 10), "name": target.Name}},
	})
}

func (p postmark) previewVerifyDomain(ctx context.Context, args json.RawMessage, summaryZH, summaryEN string) (json.RawMessage, error) {
	var input struct {
		DomainID json.RawMessage `json:"domainId"`
	}
	if err := decodeArgs(args, &input); err != nil {
		return nil, err
	}
	domainID, err := verifyDomainID(input.DomainID)
	if err != nil {
		return nil, err
	}
	var target postmarkResource
	if err := p.json(ctx, http.MethodGet, domainPath(domainID), nil, &target); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(target.Name)
	if target.ID != domainID || name == "" {
		return nil, errBadReply
	}
	return json.Marshal(map[string]any{
		"summary": map[string]string{"zh": summaryZH, "en": summaryEN},
		"lines":   []map[string]string{{"zh": "发信域名：" + name, "en": "Sending domain: " + name}},
	})
}

func (p postmark) previewVerifyDKIM(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	return p.previewVerifyDomain(ctx, args, "验证 DKIM", "Verify DKIM")
}

func (p postmark) previewVerifyReturnPath(ctx context.Context, args json.RawMessage) (json.RawMessage, error) {
	return p.previewVerifyDomain(ctx, args, "验证退信地址", "Verify return path")
}

// Resource actions expand $id to a string. Existing callers can still pass an integer.
func deleteDomainID(raw json.RawMessage) (int64, error) {
	var id int64
	if len(raw) != 0 && raw[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return 0, &InputFieldError{Field: "domainId"}
		}
		parsed, err := strconv.ParseUint(value, 10, 63)
		if err == nil {
			id = int64(parsed)
		}
	} else if json.Unmarshal(raw, &id) != nil {
		return 0, &InputFieldError{Field: "domainId"}
	}
	if id <= 0 {
		return 0, &InputFieldError{Field: "domainId"}
	}
	return id, nil
}

func verifyDomainID(raw json.RawMessage) (int64, error) {
	var id int64
	if len(raw) == 0 || raw[0] == '"' || json.Unmarshal(raw, &id) != nil || id <= 0 {
		return 0, &InputFieldError{Field: "domainId"}
	}
	return id, nil
}

func domainPath(id int64) string {
	return "/domains/" + strconv.FormatInt(id, 10)
}

func (p postmark) resources(ctx context.Context, kind, cursor string) (json.RawMessage, error) {
	const pageSize = 50
	if kind != "" && kind != "mail_domain" {
		return nil, &InputFieldError{Field: "kind"}
	}
	page, err := nextPage(cursor)
	if err != nil {
		return nil, &InputFieldError{Field: "cursor"}
	}
	result := OpsResources{Status: "ok", Rows: make([]OpsResource, 0, pageSize)}
	offset := (page - 1) * pageSize
	var response struct {
		Total   int                `json:"TotalCount"`
		Domains []postmarkResource `json:"Domains"`
	}
	if err := p.json(ctx, http.MethodGet, postmarkPage("/domains", pageSize, offset), nil, &response); err != nil {
		return nil, err
	}
	result.Total = response.Total
	for _, row := range response.Domains {
		state := "unverified"
		if row.SPFVerified && row.DKIMVerified && row.ReturnPathVerified {
			state = "verified"
		}
		detail := "SPF: " + postmarkVerification(row.SPFVerified) + " · DKIM: " + postmarkVerification(row.DKIMVerified) +
			" · Return-Path: " + postmarkVerification(row.ReturnPathVerified)
		result.Rows = append(result.Rows, OpsResource{ID: strconv.FormatInt(row.ID, 10), Kind: "mail_domain",
			Name: row.Name, State: state, Detail: detail, Actions: []string{"delete"}})
	}
	if offset+len(result.Rows) < result.Total {
		result.Next = strconv.Itoa(page + 1)
	}
	return json.Marshal(result)
}

func postmarkVerification(verified bool) string {
	if verified {
		return "✓"
	}
	return "—"
}

func postmarkPage(path string, count, offset int) string {
	return path + "?count=" + strconv.Itoa(count) + "&offset=" + strconv.Itoa(offset)
}

func (p postmark) json(ctx context.Context, method, path string, body []byte, result any) error {
	req, err := apiRequest(ctx, method, "https://"+apiHost+path, body)
	if err != nil {
		return err
	}
	status, data, err := p.request(req)
	if err != nil {
		return err
	}
	defer clear(data)
	if status < 200 || status >= 300 {
		var failure struct {
			Code    int    `json:"ErrorCode"`
			Message string `json:"Message"`
		}
		_ = json.Unmarshal(data, &failure)
		return &UpstreamError{Status: status, VendorCode: strconv.Itoa(failure.Code), Reason: failure.Message}
	}
	if json.Unmarshal(data, result) != nil {
		return errUncertainOutcome
	}
	return nil
}
