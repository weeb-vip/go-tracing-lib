package tracing_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/weeb-vip/go-tracing-lib/tracing"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// A request context does not descend from the context SetupOTelSDK returns,
// so it must still resolve the configured service name. Before this, spans
// started on a request path were recorded under the instrumentation library
// "undefined-service-name".
func TestTracerFromContext_UsesConfiguredServiceNameOnUnrelatedContext(t *testing.T) {
	a := assert.New(t)

	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))

	shutdown, _, err := tracing.SetupOTelSDK(context.Background(), tracing.TracingConfig{
		ServiceName: "anime-api",
		Provider: tracing.Provider{
			TracerProvider: provider,
			Shutdown:       provider.Shutdown,
		},
	})
	a.NoError(err)
	defer func() { a.NoError(shutdown(context.Background())) }()

	requestCtx := context.Background()
	a.Equal("anime-api", tracing.GetServiceName(requestCtx))

	_, span := tracing.TracerFromContext(requestCtx).Start(requestCtx, "request")
	span.End()

	ended := recorder.Ended()
	if a.Len(ended, 1) {
		a.Equal("anime-api", ended[0].InstrumentationScope().Name)
	}
}
