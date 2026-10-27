package agent

import "context"

type textProgressKey struct{}

// WithTextProgress gives a plain-text model call a scoped observer for its accumulated answer.
func WithTextProgress(ctx context.Context, observe func(string)) context.Context {
	return context.WithValue(ctx, textProgressKey{}, observe)
}

// TextProgress returns the optional observer attached to this model call.
func TextProgress(ctx context.Context) func(string) {
	observe, _ := ctx.Value(textProgressKey{}).(func(string))
	return observe
}
