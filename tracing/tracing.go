package tracing

import (
	"context"
	"errors"
	"sync/atomic"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Tracer struct{}
type serviceName struct{}

// undefinedServiceName is what GetServiceName reports before SetupOTelSDK runs.
const undefinedServiceName = "undefined-service-name"

// defaultServiceName is the service name SetupOTelSDK was given.
//
// SetupOTelSDK also stores the name on the context it returns, but only that
// context and its descendants carry it. A request context comes from the HTTP
// server, not from the setup context, so before this fallback every tracer
// created on a request path was named "undefined-service-name" -- which is what
// Tempo showed as the instrumentation library on every span.
var defaultServiceName atomic.Value // string

type Provider struct {
	TracerProvider trace.TracerProvider
	Shutdown       func(ctx context.Context) error
}

type TracingConfig struct {
	Provider    Provider
	ServiceName string
}

func SetupOTelSDK(ctx context.Context, config TracingConfig) (func(context.Context) error, context.Context, error) {
	var shutdownFuncs []func(context.Context) error

	// shutdown calls cleanup functions registered via shutdownFuncs.
	// The errors from the calls are joined.
	// Each registered cleanup will be invoked once.
	shutdown := func(ctx context.Context) error {
		var err error
		for _, fn := range shutdownFuncs {
			err = errors.Join(err, fn(ctx))
		}
		shutdownFuncs = nil
		return err
	}

	// Set up propagator.
	prop := newPropagator()
	otel.SetTextMapPropagator(prop)

	shutdownFuncs = append(shutdownFuncs, config.Provider.Shutdown)

	otel.SetTracerProvider(config.Provider.TracerProvider)

	tracer := otel.Tracer(config.ServiceName)
	// save tracer to ctx
	ctx = context.WithValue(ctx, Tracer{}, tracer)
	ctx = context.WithValue(ctx, serviceName{}, config.ServiceName)
	defaultServiceName.Store(config.ServiceName)

	return shutdown, ctx, nil
}

// GetServiceName returns the service name stored on ctx, falling back to the
// one SetupOTelSDK was configured with, so contexts that do not descend from
// the setup context still resolve it.
func GetServiceName(ctx context.Context) string {
	if name, ok := ctx.Value(serviceName{}).(string); ok && name != "" {
		return name
	}
	if name, ok := defaultServiceName.Load().(string); ok && name != "" {
		return name
	}
	return undefinedServiceName
}

func newPropagator() propagation.TextMapPropagator {
	return propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	)
}

// TracerFromContext returns the tracer stored on ctx, or one named after the
// service when ctx carries none. otel.Tracer returns the same tracer for the
// same name, so creating one per call costs nothing.
func TracerFromContext(ctx context.Context) trace.Tracer {
	if tracer, ok := ctx.Value(Tracer{}).(trace.Tracer); ok {
		return tracer
	}

	return otel.Tracer(GetServiceName(ctx))
}
