// Package mcptransport adapts authenticated MCP requests to Forklane application services.
package mcptransport

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	ad "server-greate/internal/domain/access"
	rd "server-greate/internal/domain/runtime"
	wd "server-greate/internal/domain/workspace"
	"server-greate/internal/service/artifact"
	"server-greate/internal/service/bundle"
	"server-greate/internal/service/creative"
	export "server-greate/internal/service/export"
	"server-greate/internal/service/mediaimport"
	"server-greate/internal/service/runtime"
	"server-greate/internal/service/workspace"
	"server-greate/skills"
)

type Authenticator interface {
	Authenticate(context.Context, string) (string, error)
}

type Dependencies struct {
	Skills      skills.Catalog
	Access      Authenticator
	Projects    *workspace.Service
	Runtime     *runtime.Service
	Creative    *creative.Service
	Exports     *export.Service
	Bundles     *bundle.Service
	MediaImport *mediaimport.Service
	Artifacts   *artifact.Service
}

// NewHandler exposes a stateless MCP endpoint with bearer authentication on every request.
func NewHandler(deps Dependencies) http.Handler {
	server := newServer(deps)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 4 << 20})
	verify := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		owner, err := deps.Access.Authenticate(ctx, token)
		if err != nil {
			if errors.Is(err, ad.ErrUnauthorized) {
				return nil, auth.ErrInvalidToken
			}
			return nil, errors.New("credential verification unavailable")
		}
		return &auth.TokenInfo{UserID: owner}, nil
	}
	return auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})(handler)
}

// newServer registers narrow tools that share the browser's business services.
func newServer(deps Dependencies) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "forklane", Version: "1.1.0"}, &mcp.ServerOptions{Instructions: serverInstructions})
	registerProjects(s, deps)
	if deps.Runtime != nil {
		registerMedia(s, deps)
		registerMediaBatch(s, deps)
	}
	if deps.Creative != nil {
		registerCreative(s, deps)
	}
	registerTransfers(s, deps)
	return s
}

// addTool binds verified request identity and sanitizes service errors before returning tool results.
func addTool[In any](s *mcp.Server, name, description string, readOnly bool, fn func(context.Context, string, In) (map[string]any, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly}}, func(ctx context.Context, req *mcp.CallToolRequest, input In) (*mcp.CallToolResult, any, error) {
		if req.Extra == nil || req.Extra.TokenInfo == nil || req.Extra.TokenInfo.UserID == "" {
			return nil, nil, errors.New("authentication required")
		}
		out, err := fn(ctx, req.Extra.TokenInfo.UserID, input)
		if err != nil {
			var required *rulesRequired
			if errors.As(err, &required) {
				res := toolFailure("creative_rules_required", required.Error(), required.rules)
				text := fmt.Sprintf("%s\n\n%s\n\nrulesVersion: %s", required.Error(), required.rules["instructions"], required.rules["rulesVersion"])
				res.Content = []mcp.Content{&mcp.TextContent{Text: text}}
				return res, nil, nil
			}
			var w *wd.Error
			var r *rd.Error
			if errors.As(err, &w) {
				return toolFailure(w.Reason, w.Message, map[string]any{"currentRevisionId": w.CurrentRevisionID}), nil, nil
			}
			if errors.As(err, &r) {
				return toolFailure(r.Reason, r.Message, nil), nil, nil
			}
			return nil, nil, errors.New("operation failed; retry or inspect Forklane service health")
		}
		return nil, out, nil
	})
}

// toolFailure returns a safe business failure without turning it into a protocol error.
func toolFailure(reason, message string, data map[string]any) *mcp.CallToolResult {
	if data == nil {
		data = map[string]any{}
	}
	data["reason"], data["message"] = reason, message
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: message}}, StructuredContent: data}
}

// validKey requires a stable retry key for tools that create durable records.
func validKey(key string) error {
	if key == "" || len(key) > 128 {
		return wd.Fail("invalid_input", "idempotencyKey must contain 1 to 128 bytes")
	}
	return nil
}
