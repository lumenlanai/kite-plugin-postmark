package main

import (
	"encoding/json"
	"testing"

	"github.com/lumenlanai/kite/pluginsdk/contract"
	"github.com/lumenlanai/kite/pluginsdk/server"
)

func TestContract(t *testing.T) {
	// Exercise the shipped executable without requiring a Postmark account or
	// an internet connection. The connector tests exercise the success paths.
	meta := map[string]json.RawMessage{
		server.MetaCallID:      json.RawMessage(`"contract"`),
		server.MetaLocale:      json.RawMessage(`"en"`),
		server.MetaCredentials: json.RawMessage(`{"token":"fixture-account-token"}`),
	}
	var calls []contract.Call
	for _, test := range []struct{ name, args, field string }{
		{"get_account", `{"unexpected":true}`, ""},
		{"list_resources", `{"kind":"server"}`, "kind"},
		{"get_domain", `{"domainId":0}`, "domainId"},
		{"create_domain", `{"name":""}`, "name"},
		{"verify_dkim", `{"domainId":0}`, "domainId"},
		{"verify_return_path", `{"domainId":0}`, "domainId"},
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
