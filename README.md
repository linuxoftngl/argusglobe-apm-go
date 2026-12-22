# argusglobe-apm-go & argus-go-build (Go)

Argus-branded wrapper around OpenTelemetry for Go services:
- **`argus-go-build`**: Zero-code compile-time wrapper around `otelc go build` (Go 1.25+).
- **`otelcol-argus-logs.yaml`**: Pre-configured log forwarder template shipping `trace_id`/`span_id`-enriched JSON logs to Argus Probe.
- **`github.com/linuxoftngl/argusglobe-apm-go`**: Simple `argus.Init(...)` + `argus.HTTPHandler(...)` wrapper for manual SDK integration (any Go version).

## Zero-Code Usage (`argus-go-build` + log collector)

```bash
go install go.opentelemetry.io/otelc/tool/cmd/otelc@latest
go run ./cmd/argus-go-build -o /usr/local/bin/<your-service-name> .
```

## Manual SDK Usage

```go
shutdown, err := argus.Init(ctx, argus.Config{
    ServiceName: "<your-service-name>",
    Endpoint:    "http://localhost:4318",
})
if err != nil {
    panic(err)
}
defer shutdown(context.Background())

http.ListenAndServe(":8080", argus.HTTPHandler(mux, "http-server"))
```
