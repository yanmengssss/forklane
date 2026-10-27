package observability

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"server-greate/internal/agent"
	"server-greate/internal/config"
)

type streamModel struct{}

// Generate sends a partial SSE answer and a final result through the observer.
func (streamModel) Generate(ctx context.Context, _ agent.ModelInput) (agent.ModelOutput, error) {
	if observe := agent.TextProgress(ctx); observe != nil {
		observe("开")
		observe("开场")
	}
	return agent.ModelOutput{Answer: "开场", Tokens: 7}, nil
}

// TestLangfuseLive sends an opt-in trace to the configured project without exposing its credentials.
func TestLangfuseLive(t *testing.T) {
	if os.Getenv("FORKLANE_TEST_LIVE_LANGFUSE") != "1" {
		t.Skip("set FORKLANE_TEST_LIVE_LANGFUSE=1 to verify the configured Langfuse project")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	tracer, shutdown, err := NewLangfuse(context.Background(), cfg.Langfuse)
	if err != nil {
		t.Fatal(err)
	}
	ctx, span := tracer.Start(context.Background(), "forklane.integration-check")
	traceID := span.SpanContext().TraceID().String()
	_, err = WrapModel(streamModel{}, tracer, "integration-check").Generate(ctx, agent.ModelInput{Prompt: "Langfuse connection check"})
	span.End()
	if err != nil {
		t.Fatal(err)
	}
	flushCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = shutdown(flushCtx); err != nil {
		t.Fatal(err)
	}
	t.Logf("Langfuse trace exported: %s", traceID)
}

// TestLangfuseExport verifies OTLP authentication, generation attributes, and unchanged streamed text.
func TestLangfuseExport(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/public/otel/v1/traces" || r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("pk-lf-test:sk-lf-test")) || r.Header.Get("x-langfuse-ingestion-version") != "4" {
			t.Errorf("unexpected Langfuse request metadata: %s", r.URL.Path)
		}
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	tracer, shutdown, err := NewLangfuse(context.Background(), config.Langfuse{BaseURL: server.URL, PublicKey: "pk-lf-test", SecretKey: "sk-lf-test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, root := tracer.Start(context.Background(), "worker.job", trace.WithAttributes(attribute.String("langfuse.observation.type", "agent")))
	var drafts []string
	ctx = agent.WithTextProgress(ctx, func(s string) { drafts = append(drafts, s) })
	result, err := WrapModel(streamModel{}, tracer, "test-model").Generate(ctx, agent.ModelInput{Prompt: "写开场"})
	root.End()
	flushCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err != nil || shutdown(flushCtx) != nil || result.Answer != "开场" || strings.Join(drafts, ",") != "开,开场" {
		t.Fatalf("observed model changed its result or streaming: %v %+v %v", err, result, drafts)
	}
	if len(body) == 0 || !strings.Contains(string(body), "model.generate") || !strings.Contains(string(body), "test-model") || !strings.Contains(string(body), "worker.job") {
		t.Fatal("OTLP batch omitted the job or model generation")
	}
}
