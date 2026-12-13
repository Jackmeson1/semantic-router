//go:build !windows

package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
)

func TestStoredResponseRetainsPublicFields(t *testing.T) {
	backend := namedBackend("responses")
	t.Cleanup(backend.Close)
	const global = "global:\n  services:\n    response_api:\n      enabled: true\n"
	defaults := map[string]string{
		"tools": "[]", "tool_choice": `"auto"`, "parallel_tool_calls": "true",
		"instructions": "null", "metadata": "{}", "temperature": "null", "top_p": "null",
		"error": "null", "incomplete_details": "null",
	}
	for _, tc := range []struct {
		name, body string
		redis      bool
		settings   map[string]string
	}{
		{name: "defaults", body: `{"model":"m","input":"hello"}`},
		{name: "explicit false", body: `{"model":"m","input":"hello","parallel_tool_calls":false}`, settings: map[string]string{"parallel_tool_calls": "false"}},
		{
			name: "explicit redis", redis: true,
			body: `{"model":"m","input":"hello","instructions":"","metadata":{"session":"s-1"},
				"tools":[{"type":"function","name":"get_time","parameters":{"type":"object","properties":{}}}],
				"tool_choice":"required","parallel_tool_calls":false,"max_output_tokens":50,"temperature":0,"top_p":0.9,
				"text":{"format":{"type":"text"}},"reasoning":{"effort":"low"},"user":"u-1","prompt_cache_key":"k-1"}`,
			settings: map[string]string{
				"instructions": `""`, "metadata": `{"session":"s-1"}`,
				"tools":       `[{"type":"function","name":"get_time","parameters":{"type":"object","properties":{}}}]`,
				"tool_choice": `"required"`, "parallel_tool_calls": "false", "max_output_tokens": "50", "temperature": "0", "top_p": "0.9",
				"text": `{"format":{"type":"text"}}`, "reasoning": `{"effort":"low"}`, "user": `"u-1"`, "prompt_cache_key": `"k-1"`,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := "      store_backend: memory\n"
			if tc.redis {
				rds := miniredis.RunT(t)
				store = fmt.Sprintf("      store_backend: redis\n      redis: {address: %q}\n", rds.Addr())
			}
			base, _, _ := startDrainTestGateway(t, backend.URL, global+store)
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/v1/responses", strings.NewReader(tc.body))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			res, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer res.Body.Close()
			var live map[string]json.RawMessage
			require.NoError(t, json.NewDecoder(res.Body).Decode(&live))
			require.Equal(t, http.StatusOK, res.StatusCode, "%s", live["error"])
			var id string
			require.NoError(t, json.Unmarshal(live["id"], &id))
			require.NotEmpty(t, id)

			var stored map[string]json.RawMessage
			require.Equal(t, http.StatusOK, getJSON(t, base+"/v1/responses/"+id, &stored))
			want := maps.Clone(defaults)
			maps.Copy(want, tc.settings)
			for _, key := range slices.Sorted(maps.Keys(want)) {
				require.JSONEq(t, want[key], string(live[key]), "POST %s", key)
				got, present := stored[key]
				if !present {
					t.Errorf("GET %s absent, want %s", key, want[key])
					continue
				}
				require.JSONEq(t, want[key], string(got), "GET %s", key)
			}
		})
	}
}
