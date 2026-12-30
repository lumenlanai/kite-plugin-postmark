package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/lumenlanai/kite/pluginsdk/contract"
	"github.com/lumenlanai/kite/pluginsdk/manifest"
	"github.com/lumenlanai/kite/pluginsdk/server"
)

func TestContract(t *testing.T) {
	// Exercise the shipped executable without requiring a Postmark account or
	// an internet connection. The connector tests exercise the success paths.
	meta := map[string]json.RawMessage{
		server.MetaCallID: json.RawMessage(`"contract"`),
		server.MetaLocale: json.RawMessage(`"en"`),
	}
	var calls []contract.Call
	for _, test := range []struct{ name, args, field string }{
		{"get_account", `{"unexpected":true}`, ""},
		{"list_resources", `{"kind":"server"}`, "kind"},
		{"get_domain", `{"domainId":0}`, "domainId"},
		{"create_domain", `{"name":""}`, "name"},
		{"verify_dkim", `{"domainId":0}`, "domainId"},
		{"verify_return_path", `{"domainId":0}`, "domainId"},
		{"preview_verify_dkim", `{"domainId":0}`, "domainId"},
		{"preview_verify_return_path", `{"domainId":0}`, "domainId"},
		{"preview_delete_domain", `{"domainId":0}`, "domainId"},
		{"delete_domain", `{"domainId":0}`, "domainId"},
	} {
		calls = append(calls, contract.Call{
			Server: "postmark", Tool: test.name, Arguments: json.RawMessage(test.args), Meta: meta,
			Check: func(t *testing.T, result json.RawMessage, err error) {
				t.Helper()
				if err != nil {
					t.Fatalf("%s: %v", test.name, err)
				}
				var reply struct {
					IsError bool `json:"isError"`
					Detail  struct {
						Code  string `json:"code"`
						Field string `json:"field"`
					} `json:"structuredContent"`
				}
				if json.Unmarshal(result, &reply) != nil || !reply.IsError || reply.Detail.Code != "mcp_input_invalid" || reply.Detail.Field != test.field {
					t.Fatalf("%s: unexpected error result: %s", test.name, result)
				}
			},
		})
	}
	contract.Run(t, contract.Options{Root: ".", Calls: calls})
}

func TestResourceActionManifest(t *testing.T) {
	pluginJSON, err := os.ReadFile("plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	mcpJSON, err := os.ReadFile("mcp.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Parse(pluginJSON, mcpJSON)
	if err != nil {
		t.Fatal(err)
	}
	if m.Protocol != "1.3" {
		t.Fatalf("plugin protocol = %q, want 1.3", m.Protocol)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("manifest validation failed: %v", err)
	}
	createDomain := m.Tools["create_domain"]
	if !reflect.DeepEqual(createDomain.Creates, []string{"mail_domain"}) {
		t.Fatalf("create_domain creates = %v, want [mail_domain]", createDomain.Creates)
	}
	for _, name := range []string{"verify_dkim", "verify_return_path"} {
		previewName := "preview_" + name
		preview := m.Tools[previewName]
		if m.Tools[name].PreviewTool != previewName || preview.Risk != "read" || !preview.Internal {
			t.Fatalf("%s preview must be the internal read tool %s", name, previewName)
		}
	}
	want := map[string]*manifest.ResourceAction{
		"delete_domain": {Action: "delete", Kinds: []string{"mail_domain"}, Arguments: map[string]json.RawMessage{
			"domainId": json.RawMessage(`"$id"`),
		}},
	}
	got := make(map[string]*manifest.ResourceAction)
	for name, tool := range m.Tools {
		if tool.ResourceAction != nil {
			got[name] = tool.ResourceAction
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected resource actions: %+v", got)
	}

	const badTool = "delete_domain"
	tool := m.Tools[badTool]
	tool.Risk = "write"
	m.Tools[badTool] = tool
	var invalid *manifest.InputError
	if err := m.Validate(); !errors.As(err, &invalid) || invalid.Field != "tools."+badTool+".resourceAction" {
		t.Fatalf("invalid action risk returned %v", err)
	}
}

// The fake service stands behind the host: it receives the account token and
// echoes it, and nothing the plugin returns carries it.
func TestContractProxy(t *testing.T) {
	const token = "contract-fixture-token"
	var sent []string
	contract.Run(t, contract.Options{
		Root: ".",
		Upstream: upstreamFunc(func(req *http.Request) (*http.Response, error) {
			sent = append(sent, req.Method+" "+req.URL.String()+" "+req.Header.Get("X-Postmark-Account-Token"))
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{},
				Body: io.NopCloser(strings.NewReader(strings.ReplaceAll(`{"ID":7,"Name":"TOKEN"}`, "TOKEN", token)))}, nil
		}),
		Calls: []contract.Call{{
			Server: "postmark", Tool: "get_domain", Arguments: json.RawMessage(`{"domainId":7}`),
			Check: func(t *testing.T, result json.RawMessage, err error) {
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(result), token) || !strings.Contains(string(result), `"Name":"**********************"`) {
					t.Fatalf("plugin returned %s", result)
				}
			},
		}},
	})
	want := "GET https://api.postmarkapp.com/domains/7 contract-fixture-token"
	if len(sent) != 1 || sent[0] != want {
		t.Fatalf("service received %q, want %q", sent, want)
	}
}

type upstreamFunc func(*http.Request) (*http.Response, error)

func (f upstreamFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
