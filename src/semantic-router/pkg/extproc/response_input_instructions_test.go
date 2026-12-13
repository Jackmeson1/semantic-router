package extproc

import (
	"fmt"
	"slices"
	"testing"

	"github.com/vllm-project/semantic-router/src/semantic-router/pkg/llmprotocol"
)

func TestStoredInstructionsComeFromTheTopLevelMember(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field string
		role  string
		want  string
	}{
		{"developer, omitted", "", "developer", ""},
		{"system, omitted", "", "system", ""},
		{"developer, null", `"instructions":null,`, "developer", ""},
		{"developer, explicit", `"instructions":"Be brief.",`, "developer", "Be brief."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			format := llmprotocol.OpenAIChatV1
			router, model := routingTestRouterForFormat(format)
			store := NewMockResponseStore()
			router.ResponseAPIFilter = NewResponseAPIFilter(store)
			ctx := &RequestContext{
				Headers:      map[string]string{},
				RequestID:    "turn-1",
				SourceFormat: llmprotocol.OpenAIResponsesV1,
				TraceContext: t.Context(),
			}
			body := fmt.Sprintf(`{"model":%q,%s"input":[`+
				`{"type":"message","role":%q,"content":"Be brief."},`+
				`{"type":"message","role":"user","content":"Hello"}]}`,
				model, tc.field, tc.role)
			dispatchTestTurn(t, router, model, ctx, body)
			reply := router.handleNonStreamingResponseBody(extProcResponseFixture(format), ctx, 0, false)
			if immediate := reply.GetImmediateResponse(); immediate != nil {
				t.Fatalf("response was replaced: %s", immediate.GetBody())
			}

			record, err := store.GetResponse(t.Context(), ctx.ResponseObjectState.GeneratedResponseID)
			if err != nil {
				t.Fatal(err)
			}
			if record.Instructions != tc.want {
				t.Errorf("stored instructions = %q, want %q", record.Instructions, tc.want)
			}
			var roles []string
			for _, item := range router.ResponseAPIFilter.buildInputItemsList(record) {
				roles = append(roles, item.Role)
			}
			wantRoles := []string{tc.role, "user"}
			if tc.want != "" {
				wantRoles = append([]string{"system"}, wantRoles...)
			}
			if !slices.Equal(roles, wantRoles) {
				t.Errorf("listed roles = %v, want %v", roles, wantRoles)
			}
		})
	}
}
