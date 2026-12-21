package postmark

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/lumenlanai/kite/pluginsdk/server"
)

const fixtureToken = "fixture-account-token"

const upstreamDomain = `{"ID":7,"Name":"example.test","SPFVerified":true,"DKIMVerified":true,"ReturnPathDomainVerified":true,"DKIMHost":"dkim.example.test","DKIMTextValue":"public","DKIMPendingHost":"pending.example.test","DKIMPendingTextValue":"pending","ReturnPathDomain":"bounce.example.test","ReturnPathDomainCNAMEValue":"return.example.test","Ignored":1}`

const legacyDomain = `{"ID":7,"Name":"example.test","SPFVerified":true,"DKIMVerified":true,"ReturnPathDomainVerified":true,"DKIMHost":"dkim.example.test","DKIMTextValue":"public","DKIMPendingHost":"pending.example.test","DKIMPendingTextValue":"pending","ReturnPathDomain":"bounce.example.test","ReturnPathDomainCNAMEValue":"return.example.test"}`

func TestToolSchemas(t *testing.T) {
	plugin := fixtureServer(t, nil)
	data := plugin.Handle(t.Context(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	var reply struct {
		Result struct {
			Tools []struct {
				Name        string
				Description *string
				InputSchema json.RawMessage
			}
		}
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		t.Fatal(err)
	}
	const domain = `{"type":"object","properties":{"domainId":{"type":"integer"}},"required":["domainId"],"additionalProperties":false}`
	const deleting = `{"type":"object","properties":{"domainId":{"anyOf":[{"type":"integer"},{"type":"string","pattern":"^[0-9]+$"}]}},"required":["domainId"],"additionalProperties":false}`
	want := map[string]string{
		"get_account":           `{"type":"object","properties":{},"additionalProperties":false}`,
		"list_resources":        `{"type":"object","properties":{"kind":{"type":"string","enum":["","mail_domain"]},"cursor":{"type":"string"}},"additionalProperties":false}`,
		"get_domain":            domain,
		"create_domain":         `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"],"additionalProperties":false}`,
		"verify_dkim":           domain,
		"verify_return_path":    domain,
		"preview_delete_domain": deleting,
		"delete_domain":         deleting,
	}
	for _, tool := range reply.Result.Tools {
		schema, ok := want[tool.Name]
		if !ok || tool.Description != nil || !reflect.DeepEqual(decodeJSON(t, tool.InputSchema), decodeJSON(t, []byte(schema))) {
			t.Fatalf("unexpected tool or schema: %s %s", tool.Name, tool.InputSchema)
		}
		delete(want, tool.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing tools: %v", want)
	}
}

type vendorExchange struct {
	method, target, body string
	status               int
	response             string
}

func TestReadTools(t *testing.T) {
	for _, test := range []struct {
		name, tool, args, want string
		upstream               vendorExchange
	}{
		{"account", "get_account", `{}`, `{"domains":5,"verification":[{"ID":7,"Name":"example.test","SPFVerified":true,"DKIMVerified":true,"ReturnPathDomainVerified":true}]}`,
			vendorExchange{"GET", "/domains?count=1&offset=0", "", 200, `{"TotalCount":5,"Domains":[` + upstreamDomain + `]}`}},
		{"first page", "list_resources", `{}`, `{"status":"ok","total":51,"rows":[{"id":"7","kind":"mail_domain","name":"example.test","state":"verified","detail":"SPF: ✓ · DKIM: ✓ · Return-Path: ✓","actions":["delete"]}],"next":"2","fetchedAt":""}`,
			vendorExchange{"GET", "/domains?count=50&offset=0", "", 200, `{"TotalCount":51,"Domains":[` + upstreamDomain + `]}`}},
		{"last page", "list_resources", `{"kind":"mail_domain","cursor":"2"}`, `{"status":"ok","total":51,"rows":[{"id":"8","kind":"mail_domain","name":"other.test","state":"unverified","detail":"SPF: ✓ · DKIM: — · Return-Path: —","actions":["delete"]}],"fetchedAt":""}`,
			vendorExchange{"GET", "/domains?count=50&offset=50", "", 200, `{"TotalCount":51,"Domains":[{"ID":8,"Name":"other.test","SPFVerified":true}]}`}},
		{"empty list", "list_resources", `{"kind":""}`, `{"status":"ok","total":0,"rows":[],"fetchedAt":""}`,
			vendorExchange{"GET", "/domains?count=50&offset=0", "", 200, `{"TotalCount":0,"Domains":[]}`}},
		{"domain", "get_domain", `{"domainId":7}`, legacyDomain,
			vendorExchange{"GET", "/domains/7", "", 200, upstreamDomain}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plugin := fixtureServer(t, &test.upstream)
			result := callMCP(t, plugin, test.tool, test.args, `{"token":"`+fixtureToken+`"}`)
			assertSuccess(t, result, test.want)
		})
	}
}

func TestWriteAndDeleteTools(t *testing.T) {
	for _, test := range []struct {
		tool, args, want string
		upstream         vendorExchange
	}{
		{"create_domain", `{"name":"example.test"}`, legacyDomain,
			vendorExchange{"POST", "/domains", `{"Name":"example.test"}`, 201, upstreamDomain}},
		{"verify_dkim", `{"domainId":7}`, legacyDomain,
			vendorExchange{"PUT", "/domains/7/verifyDkim", "", 200, upstreamDomain}},
		{"verify_return_path", `{"domainId":7}`, legacyDomain,
			vendorExchange{"PUT", "/domains/7/verifyReturnPath", "", 200, upstreamDomain}},
		{"delete_domain", `{"domainId":9007199254740993}`, `{"id":9007199254740993}`,
			vendorExchange{"DELETE", "/domains/9007199254740993", "", 204, ""}},
		{"delete_domain", `{"domainId":"9007199254740993"}`, `{"id":9007199254740993}`,
			vendorExchange{"DELETE", "/domains/9007199254740993", "", 204, ""}},
	} {
		t.Run(test.tool, func(t *testing.T) {
			plugin := fixtureServer(t, &test.upstream)
			result := callMCP(t, plugin, test.tool, test.args, `{"token":"`+fixtureToken+`"}`)
			assertSuccess(t, result, test.want)
		})
	}

	t.Run("preview_delete_domain", func(t *testing.T) {
		const wantPreview = `{"summary":{"zh":"删除发信域名","en":"Delete sending domain"},"lines":[],"deletes":[{"kind":"mail_domain","name":"example.test"}]}`
		for _, test := range []struct {
			name       string
			status     int
			response   string
			frozen     bool
			wantCode   string
			resourceID bool
		}{
			{"valid target", 200, upstreamDomain, false, "", false},
			{"valid resource ID", 200, upstreamDomain, false, "", true},
			{"mismatched domain ID", 200, `{"ID":8,"Name":"example.test"}`, false, "ops_upstream_rejected", false},
			{"blank domain name", 200, `{"ID":7,"Name":" \t "}`, false, "ops_upstream_rejected", false},
			{"missing frozen target", 404, `{"ErrorCode":12,"Message":"no domain"}`, true, "ops_preview_stale", false},
			{"missing initial target", 404, `{"ErrorCode":12,"Message":"no domain"}`, false, "not_found", false},
		} {
			t.Run(test.name, func(t *testing.T) {
				plugin := fixtureServer(t, &vendorExchange{"GET", "/domains/7", "", test.status, test.response})
				meta := map[string]json.RawMessage{
					server.MetaCredentials: json.RawMessage(`{"token":"` + fixtureToken + `"}`),
				}
				if test.frozen {
					meta[server.MetaPreview] = json.RawMessage(wantPreview)
				}
				args := `{"domainId":7}`
				if test.resourceID {
					args = `{"domainId":"7"}`
				}
				result := callMCPWithMeta(t, plugin, "preview_delete_domain", args, meta)
				if test.wantCode == "" {
					assertSuccess(t, result, wantPreview)
					return
				}
				want := map[string]any{"code": test.wantCode}
				if !result.IsError || !reflect.DeepEqual(decodeJSON(t, result.StructuredContent), want) {
					t.Fatalf("preview result = %s, want error %s", result.StructuredContent, test.wantCode)
				}
			})
		}
	})
}

func TestErrorsAndCredentialRedaction(t *testing.T) {
	for _, test := range []struct {
		name, tool, args, credentials, code, field string
		upstream                                   *vendorExchange
	}{
		{"missing token", "get_account", `{}`, `{}`, "ops_permission_denied", "", nil},
		{"bad kind", "list_resources", `{"kind":null}`, `{"token":"` + fixtureToken + `"}`, "mcp_input_invalid", "kind", nil},
		{"bad cursor", "list_resources", `{"cursor":"10001"}`, `{"token":"` + fixtureToken + `"}`, "mcp_input_invalid", "cursor", nil},
		{"bad domain ID", "verify_dkim", `{"domainId":-1}`, `{"token":"` + fixtureToken + `"}`, "mcp_input_invalid", "domainId", nil},
		{"vendor permission", "get_domain", `{"domainId":7}`, `{"token":"` + fixtureToken + `"}`, "ops_permission_denied", "",
			&vendorExchange{"GET", "/domains/7", "", 401, `{"ErrorCode":10,"Message":"` + fixtureToken + `"}`}},
		{"vendor rejection", "get_domain", `{"domainId":7}`, `{"token":"` + fixtureToken + `"}`, "ops_upstream_rejected", "",
			&vendorExchange{"GET", "/domains/7", "", 404, `{"ErrorCode":12,"Message":"no domain"}`}},
		{"malformed reply", "get_domain", `{"domainId":7}`, `{"token":"` + fixtureToken + `"}`, "ops_outcome_unknown", "",
			&vendorExchange{"GET", "/domains/7", "", 200, `not JSON`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plugin := fixtureServer(t, test.upstream)
			result := callMCP(t, plugin, test.tool, test.args, test.credentials)
			var detail struct{ Code, Field string }
			if json.Unmarshal(result.StructuredContent, &detail) != nil || !result.IsError || detail.Code != test.code || detail.Field != test.field {
				t.Fatalf("unexpected error result: %+v", result)
			}
		})
	}
	for _, tc := range []struct {
		name, body, code string
		status           int
	}{
		{"503", `{"ErrorCode":1,"Message":"unavailable"}`, "ops_outcome_unknown", http.StatusServiceUnavailable},
		{"truncated JSON", `{"ID":7,"Name":`, "ops_outcome_unknown", http.StatusCreated},
		{"incomplete body", "", "ops_outcome_unknown", http.StatusCreated},
		{"oversized body", strings.Repeat(" ", 1<<20) + "{}", "ops_outcome_unknown", http.StatusCreated},
		{"connection interrupted", "", "ops_outcome_unknown", 0},
		{"mapped 4xx", `{"ErrorCode":10,"Message":"unauthorized"}`, "ops_permission_denied", http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plugin, err := newServer("postmark", "1.0.0", func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodPost || req.URL.Path != "/domains" {
					t.Fatal("expected a domain creation request")
				}
				if tc.status == 0 {
					return nil, &url.Error{Op: "Post", Err: io.ErrUnexpectedEOF}
				}
				var body io.Reader = strings.NewReader(tc.body)
				if tc.name == "incomplete body" {
					body = iotest.ErrReader(io.ErrUnexpectedEOF)
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(body)}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			result := callMCP(t, plugin, "create_domain", `{"name":"example.test"}`, `{"token":"`+fixtureToken+`"}`)
			want := map[string]any{"code": tc.code}
			if !result.IsError || !reflect.DeepEqual(decodeJSON(t, result.StructuredContent), want) {
				t.Fatalf("create result = %s, want error %s", result.StructuredContent, tc.code)
			}
		})
	}
	t.Run("encoded credentials in success", func(t *testing.T) {
		plugin := fixtureServer(t, &vendorExchange{"GET", "/domains/7", "", 200,
			`{"ID":7,"Name":"fixture-account-token","DKIMHost":"Zml4dHVyZS1hY2NvdW50LXRva2Vu"}`})
		result := callMCP(t, plugin, "get_domain", `{"domainId":7}`, `{"token":"`+fixtureToken+`"}`)
		assertSuccess(t, result, `{"ID":7,"Name":"[已隐藏]","SPFVerified":false,"DKIMVerified":false,"ReturnPathDomainVerified":false,"DKIMHost":"[已隐藏]","DKIMTextValue":"","DKIMPendingHost":"","DKIMPendingTextValue":"","ReturnPathDomain":"","ReturnPathDomainCNAMEValue":""}`)
	})
}

func fixtureServer(t *testing.T, exchange *vendorExchange) *server.Server {
	t.Helper()
	var calls atomic.Int32
	if exchange == nil {
		plugin, err := newServer("postmark", "1.0.0", func(*http.Request) (*http.Response, error) {
			t.Error("unexpected vendor request")
			return nil, fmt.Errorf("unexpected vendor request")
		})
		if err != nil {
			t.Fatal(err)
		}
		return plugin
	}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		body, err := io.ReadAll(req.Body)
		if err != nil || req.Method != exchange.method || req.URL.RequestURI() != exchange.target || string(body) != exchange.body {
			t.Errorf("vendor request: %s %s body %q, err %v", req.Method, req.URL.RequestURI(), body, err)
		}
		if req.Header.Get("X-Postmark-Account-Token") != fixtureToken || req.Header.Get("Accept") != "application/json" {
			t.Error("missing Postmark account or Accept header")
		}
		wantContentType := ""
		if exchange.body != "" {
			wantContentType = "application/json"
		}
		if req.Header.Get("Content-Type") != wantContentType {
			t.Errorf("Content-Type = %q, want %q", req.Header.Get("Content-Type"), wantContentType)
		}
		w.WriteHeader(exchange.status)
		if exchange.response != "" {
			_, _ = io.WriteString(w, exchange.response)
		}
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() {
		if got := calls.Load(); got != 1 {
			t.Errorf("vendor request count = %d, want 1", got)
		}
	})
	address, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := upstream.Client()
	plugin, err := newServer("postmark", "1.0.0", func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" || req.URL.Host != "api.postmarkapp.com" {
			return nil, fmt.Errorf("unexpected vendor origin: %s", req.URL)
		}
		local := req.Clone(req.Context())
		local.URL.Host = address.Host
		return client.Do(local)
	})
	if err != nil {
		t.Fatal(err)
	}
	return plugin
}

type toolReply struct {
	Content           []struct{ Type, Text string }
	IsError           bool
	StructuredContent json.RawMessage
}

func callMCP(t *testing.T, plugin *server.Server, tool, args, credentials string) toolReply {
	t.Helper()
	return callMCPWithMeta(t, plugin, tool, args, map[string]json.RawMessage{
		server.MetaCredentials: json.RawMessage(credentials),
	})
}

func callMCPWithMeta(t *testing.T, plugin *server.Server, tool, args string, meta map[string]json.RawMessage) toolReply {
	t.Helper()
	metadata, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	request := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s,"_meta":%s}}`,
		tool, args, metadata)
	var envelope struct {
		Result *toolReply
		Error  json.RawMessage
	}
	data := plugin.Handle(t.Context(), []byte(request))
	if json.Unmarshal(data, &envelope) != nil || envelope.Result == nil || envelope.Error != nil {
		t.Fatalf("unexpected MCP reply: %s", data)
	}
	result := *envelope.Result
	if len(result.Content) != 1 || result.Content[0].Type != "text" {
		t.Fatalf("unexpected MCP text content: %+v", result.Content)
	}
	if strings.Contains(string(data), fixtureToken) || strings.Contains(string(data), "Zml4dHVyZS1hY2NvdW50LXRva2Vu") {
		t.Fatal("MCP reply exposed the synthetic credential")
	}
	return result
}

func assertSuccess(t *testing.T, reply toolReply, want string) {
	t.Helper()
	if reply.IsError || !reflect.DeepEqual(decodeJSON(t, reply.StructuredContent), decodeJSON(t, []byte(want))) ||
		!reflect.DeepEqual(decodeJSON(t, []byte(reply.Content[0].Text)), decodeJSON(t, []byte(want))) {
		t.Fatalf("tool result = %s, want %s", reply.StructuredContent, want)
	}
}

func decodeJSON(t *testing.T, raw []byte) any {
	t.Helper()
	var data any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil {
		t.Fatal(err)
	}
	return data
}
