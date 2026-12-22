// Package argus provides an Argus-branded wrapper around OpenTelemetry
// distributed tracing and correlated structured logging (log/slog) for Go services.
package argus

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

const DefaultEndpoint = "http://localhost:4318"

// Config configures Argus APM tracing and optional correlated log export.
type Config struct {
	ServiceName string
	Endpoint    string
	Environment string
	DisableLogs bool
}

// Init initializes Argus APM trace and log exporters and bridges standard log/slog.
// Any unset Config field falls back to ARGUS_* env vars, then OTEL_* env vars.
func Init(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	serviceName := firstNonEmpty(
		cfg.ServiceName,
		os.Getenv("ARGUS_SERVICE_NAME"),
		os.Getenv("OTEL_SERVICE_NAME"),
		"go-service",
	)
	endpoint := strings.TrimRight(firstNonEmpty(
		cfg.Endpoint,
		os.Getenv("ARGUS_ENDPOINT"),
		os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		DefaultEndpoint,
	), "/")
	envName := firstNonEmpty(cfg.Environment, os.Getenv("ARGUS_ENV"))

	// Ensure standard OTel env vars are populated for any nested libraries.
	_ = os.Setenv("OTEL_SERVICE_NAME", serviceName)
	_ = os.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)
	_ = os.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")
	_ = os.Setenv("OTEL_METRICS_EXPORTER", "none")

	resOpts := []resource.Option{
		resource.WithFromEnv(),
		resource.WithAttributes(semconv.ServiceName(serviceName)),
	}
	if envName != "" {
		resOpts = append(resOpts, resource.WithAttributes(semconv.DeploymentEnvironment(envName)))
	}
	res, err := resource.New(ctx, resOpts...)
	if err != nil {
		return nil, err
	}

	traceExp, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(endpoint+"/v1/traces"),
		otlptracehttp.WithInsecure(),
	)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExp),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	disableLogs := cfg.DisableLogs || isFalseEnv(os.Getenv("ARGUS_LOGS_ENABLED"))
	var lp *sdklog.LoggerProvider
	if !disableLogs {
		logExp, err := otlploghttp.New(ctx,
			otlploghttp.WithEndpointURL(endpoint+"/v1/logs"),
			otlploghttp.WithInsecure(),
		)
		if err != nil {
			_ = tp.Shutdown(ctx)
			return nil, err
		}
		lp = sdklog.NewLoggerProvider(
			sdklog.WithProcessor(sdklog.NewBatchProcessor(logExp)),
			sdklog.WithResource(res),
		)
		global.SetLoggerProvider(lp)
		slog.SetDefault(otelslog.NewLogger(serviceName))
	}

	return func(shutdownCtx context.Context) error {
		if lp != nil {
			return errors.Join(tp.Shutdown(shutdownCtx), lp.Shutdown(shutdownCtx))
		}
		return tp.Shutdown(shutdownCtx)
	}, nil
}

// HTTPHandler wraps an http.Handler with Argus distributed tracing.
func HTTPHandler(handler http.Handler, operation string) http.Handler {
	return otelhttp.NewHandler(handler, operation)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func isFalseEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "false", "0", "no":
		return true
	default:
		return false
	}
}
