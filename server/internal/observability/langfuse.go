package observability

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"server-greate/internal/agent"
	"server-greate/internal/config"
)

// NewLangfuse configures a bounded OTLP exporter and returns a worker tracer plus shutdown function.
func NewLangfuse(ctx context.Context, cfg config.Langfuse) (trace.Tracer, func(context.Context) error, error) {
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	if cfg.BaseURL == "" {
		return otel.Tracer("forklane/worker"), func(context.Context) error { return nil }, nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte(cfg.PublicKey + ":" + cfg.SecretKey))
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(strings.TrimRight(cfg.BaseURL, "/")+"/api/public/otel/v1/traces"),
		otlptracehttp.WithHeaders(map[string]string{"Authorization": "Basic " + auth, "x-langfuse-ingestion-version": "4"}),
		otlptracehttp.WithTimeout(5*time.Second),
	)
	if err != nil {
		return nil, nil, errors.New("cannot initialize Langfuse exporter")
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter), sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "forklane-worker"))))
	return provider.Tracer("forklane/worker"), provider.Shutdown, nil
}

type observedModel struct {
	inner  agent.Model
	tracer trace.Tracer
	name   string
}

// WrapModel records each real model attempt as a Langfuse generation under the current job trace.
func WrapModel(inner agent.Model, tracer trace.Tracer, name string) agent.Model {
	return observedModel{inner: inner, tracer: tracer, name: name}
}

// Metadata preserves the original model identity for worker result records.
func (m observedModel) Metadata() (string, string) {
	if model, ok := m.inner.(interface{ Metadata() (string, string) }); ok {
		return model.Metadata()
	}
	return "unknown", m.name
}

// Generate records model duration, token usage, errors, and bounded text without altering the SSE observer.
func (m observedModel) Generate(ctx context.Context, in agent.ModelInput) (agent.ModelOutput, error) {
	skills := make([]string, 0, len(in.ActiveSkills))
	for _, skill := range in.ActiveSkills {
		skills = append(skills, skill.Name)
	}
	input, _ := json.Marshal(map[string]any{"prompt": in.Prompt, "systemMessage": in.SystemMessage, "conversation": in.Conversation, "skills": skills})
	ctx, span := m.tracer.Start(ctx, "model.generate", trace.WithAttributes(
		attribute.String("langfuse.observation.type", "generation"),
		attribute.String("langfuse.observation.model.name", m.name),
		attribute.String("langfuse.observation.input", string(input)),
	))
	defer span.End()
	if len(in.ActiveSkills) > 0 {
		role := in.ActiveSkills[len(in.ActiveSkills)-1].Name
		span.SetAttributes(attribute.String("langfuse.trace.metadata.agent_role", role))
	}
	var partial string
	if observe := agent.TextProgress(ctx); observe != nil {
		ctx = agent.WithTextProgress(ctx, func(answer string) {
			partial = answer
			observe(answer)
		})
	}
	out, err := m.inner.Generate(ctx, in)
	if out.Answer != "" {
		partial = out.Answer
	}
	if partial != "" {
		span.SetAttributes(attribute.String("langfuse.observation.output", strconv.Quote(partial)))
	}
	if out.Tokens > 0 {
		span.SetAttributes(attribute.Int("gen_ai.usage.total_tokens", out.Tokens))
	}
	if err != nil {
		span.RecordError(err)
		span.SetAttributes(attribute.String("langfuse.observation.level", "ERROR"))
	}
	return out, err
}
