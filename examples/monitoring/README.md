# Monitoring and Observability Example

This example demonstrates how to set up comprehensive monitoring and observability for the Go AI SDK Gateway using Prometheus, Grafana, and OpenTelemetry.

## Architecture

```
┌─────────────────┐    ┌──────────────────┐    ┌─────────────────┐
│   Go AI Gateway │    │    Prometheus    │    │     Grafana     │
│                 │    │                  │    │                 │
│ ┌─────────────┐ │    │ ┌──────────────┐ │    │ ┌─────────────┐ │
│ │   Metrics   │◄├────┤ │   Scraper    │ │    │ │  Dashboard  │ │
│ │  Endpoint   │ │    │ │              │ │    │ │             │ │
│ └─────────────┘ │    │ └──────────────┘ │    │ └─────────────┘ │
│                 │    │                  │    │                 │
│ ┌─────────────┐ │    │ ┌──────────────┐ │    │ ┌─────────────┐ │
│ │   Tracing   │◄├────┤ │   Storage    │◄├────┤ │   Alerts    │ │
│ │   Export    │ │    │ │              │ │    │ │             │ │
│ └─────────────┘ │    │ └──────────────┘ │    │ └─────────────┘ │
└─────────────────┘    └──────────────────┘    └─────────────────┘
```

## Features

- **Prometheus Metrics**: Request rates, latency, errors, costs, and resource usage
- **Grafana Dashboard**: Visual monitoring with alerts and notifications
- **OpenTelemetry Tracing**: Distributed tracing for request flows
- **Log Aggregation**: Structured logging with correlation IDs
- **Alerting**: Proactive notifications for issues and anomalies

## Quick Start

### Docker Compose Setup

1. **Start the monitoring stack**:
   ```bash
   cd examples/monitoring
   docker-compose up -d
   ```

2. **Access services**:
   - Grafana: http://localhost:3000 (admin/admin)
   - Prometheus: http://localhost:9090
   - Jaeger: http://localhost:16686

3. **Import dashboard**:
   - Go to Grafana → Dashboards → Import
   - Upload `grafana-dashboard.json`
   - Configure Prometheus data source

## Configuration Files

### Docker Compose (`docker-compose.yml`)

```yaml
version: '3.8'

services:
  prometheus:
    image: prom/prometheus:latest
    container_name: prometheus
    ports:
      - "9090:9090"
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml
      - prometheus_data:/prometheus
    command:
      - '--config.file=/etc/prometheus/prometheus.yml'
      - '--storage.tsdb.path=/prometheus'
      - '--web.console.libraries=/etc/prometheus/console_libraries'
      - '--web.console.templates=/etc/prometheus/consoles'
      - '--storage.tsdb.retention.time=200h'
      - '--web.enable-lifecycle'

  grafana:
    image: grafana/grafana:latest
    container_name: grafana
    ports:
      - "3000:3000"
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=admin
    volumes:
      - grafana_data:/var/lib/grafana
      - ./grafana/provisioning:/etc/grafana/provisioning
      - ./grafana/dashboards:/var/lib/grafana/dashboards

  jaeger:
    image: jaegertracing/all-in-one:latest
    container_name: jaeger
    ports:
      - "16686:16686"
      - "14268:14268"
    environment:
      - COLLECTOR_OTLP_ENABLED=true

  loki:
    image: grafana/loki:latest
    container_name: loki
    ports:
      - "3100:3100"
    volumes:
      - ./loki-config.yml:/etc/loki/local-config.yaml
    command: -config.file=/etc/loki/local-config.yaml

  promtail:
    image: grafana/promtail:latest
    container_name: promtail
    volumes:
      - ./promtail-config.yml:/etc/promtail/config.yml
      - /var/log:/var/log:ro
    command: -config.file=/etc/promtail/config.yml

volumes:
  prometheus_data:
  grafana_data:
```

### Prometheus Configuration (`prometheus.yml`)

```yaml
global:
  scrape_interval: 15s
  evaluation_interval: 15s

rule_files:
  - "alert_rules.yml"

alerting:
  alertmanagers:
    - static_configs:
        - targets:
          - alertmanager:9093

scrape_configs:
  - job_name: 'go-ai-gateway'
    static_configs:
      - targets: ['host.docker.internal:8080']
    metrics_path: /metrics
    scrape_interval: 10s
    scrape_timeout: 5s

  - job_name: 'prometheus'
    static_configs:
      - targets: ['localhost:9090']
```

### Alert Rules (`alert_rules.yml`)

```yaml
groups:
  - name: go-ai-gateway
    rules:
      - alert: HighErrorRate
        expr: rate(llm_errors_total[5m]) / rate(llm_requests_total[5m]) > 0.05
        for: 2m
        labels:
          severity: warning
        annotations:
          summary: "High error rate detected"
          description: "Error rate is {{ $value | humanizePercentage }} for the last 5 minutes"

      - alert: HighLatency
        expr: histogram_quantile(0.95, rate(llm_latency_seconds_bucket[5m])) > 2
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "High latency detected"
          description: "95th percentile latency is {{ $value }}s"

      - alert: ServiceDown
        expr: up{job="go-ai-gateway"} == 0
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "Go AI Gateway is down"
          description: "Go AI Gateway has been down for more than 1 minute"

      - alert: HighCostRate
        expr: rate(llm_cost_usd_total[1h]) > 10
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "High cost rate detected"
          description: "Cost rate is ${{ $value }}/hour"

      - alert: QueueBacklog
        expr: queue_depth > 100
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "Request queue backlog"
          description: "Queue depth is {{ $value }} requests"

      - alert: LowCacheHitRate
        expr: rate(llm_cache_hits_total[5m]) / (rate(llm_cache_hits_total[5m]) + rate(llm_cache_misses_total[5m])) < 0.5
        for: 10m
        labels:
          severity: info
        annotations:
          summary: "Low cache hit rate"
          description: "Cache hit rate is {{ $value | humanizePercentage }}"
```

## Metrics Reference

### Request Metrics

| Metric | Type | Description | Labels |
|--------|------|-------------|--------|
| `llm_requests_total` | Counter | Total number of requests | `provider`, `model`, `route`, `tenant` |
| `llm_errors_total` | Counter | Total number of errors | `code`, `provider`, `tenant` |
| `llm_latency_seconds` | Histogram | Request latency distribution | `provider`, `model`, `tenant` |

### Token and Cost Metrics

| Metric | Type | Description | Labels |
|--------|------|-------------|--------|
| `llm_tokens_total` | Counter | Total tokens processed | `role`, `provider`, `model`, `tenant` |
| `llm_cost_usd_total` | Counter | Total cost in USD | `provider`, `model`, `tenant` |

### System Metrics

| Metric | Type | Description | Labels |
|--------|------|-------------|--------|
| `llm_active_streams` | Gauge | Current active streams | `tenant` |
| `queue_depth` | Gauge | Current queue depth | - |
| `llm_cache_hits_total` | Counter | Cache hits | `tenant` |
| `llm_cache_misses_total` | Counter | Cache misses | `tenant` |

## Dashboard Panels

### Overview Panels

1. **Request Rate**: Real-time requests per second
2. **Error Rate**: Percentage of failed requests
3. **Active Streams**: Current streaming connections
4. **Total Cost**: Cumulative spending in USD

### Performance Panels

5. **Request Latency**: P50, P95, P99 latency percentiles
6. **Requests by Provider**: Provider usage breakdown
7. **Token Usage**: Prompt vs completion token rates
8. **Cache Hit Rate**: Caching effectiveness

### Analysis Panels

9. **Error Breakdown**: Error types distribution
10. **Cost by Provider**: Spending by provider
11. **Queue Depth**: Request queue monitoring
12. **Top Models**: Most used models
13. **Response Time Heatmap**: Latency distribution

## Alerting Setup

### Slack Integration

1. **Create Slack webhook**:
   - Go to Slack → Apps → Incoming Webhooks
   - Create webhook for your channel
   - Copy webhook URL

2. **Configure Alertmanager**:
   ```yaml
   # alertmanager.yml
   global:
     slack_api_url: 'YOUR_SLACK_WEBHOOK_URL'

   route:
     group_by: ['alertname']
     group_wait: 10s
     group_interval: 10s
     repeat_interval: 1h
     receiver: 'slack-notifications'

   receivers:
   - name: 'slack-notifications'
     slack_configs:
     - channel: '#alerts'
       title: 'Go AI Gateway Alert'
       text: '{{ range .Alerts }}{{ .Annotations.summary }}\n{{ .Annotations.description }}{{ end }}'
   ```

### Email Alerts

```yaml
# alertmanager.yml
global:
  smtp_smarthost: 'smtp.gmail.com:587'
  smtp_from: 'alerts@yourcompany.com'

receivers:
- name: 'email-notifications'
  email_configs:
  - to: 'team@yourcompany.com'
    subject: 'Go AI Gateway Alert'
    body: |
      {{ range .Alerts }}
      Alert: {{ .Annotations.summary }}
      Description: {{ .Annotations.description }}
      {{ end }}
```

## OpenTelemetry Tracing

### Gateway Configuration

```go
// internal/tracing/tracer.go
func InitTracer() {
    exporter, err := jaeger.New(jaeger.WithCollectorEndpoint(
        jaeger.WithEndpoint("http://jaeger:14268/api/traces"),
    ))
    if err != nil {
        log.Fatal(err)
    }

    tp := trace.NewTracerProvider(
        trace.WithBatcher(exporter),
        trace.WithResource(resource.NewWithAttributes(
            semconv.SchemaURL,
            semconv.ServiceNameKey.String("go-ai-gateway"),
            semconv.ServiceVersionKey.String("1.0.0"),
        )),
    )

    otel.SetTracerProvider(tp)
}
```

### Trace Instrumentation

```go
// Example trace spans
func (r *Router) RouteRequest(ctx context.Context, req types.ChatRequest) (*RouteDecision, error) {
    tracer := otel.Tracer("router")
    ctx, span := tracer.Start(ctx, "route_decision")
    defer span.End()

    span.SetAttributes(
        attribute.String("model", req.Model),
        attribute.String("tenant", req.Metadata.TenantID),
    )

    // Route logic...
    
    span.SetAttributes(
        attribute.String("selected_provider", decision.Provider),
        attribute.String("route_reason", decision.Reason),
    )

    return decision, nil
}
```

## Log Aggregation

### Structured Logging

```go
// Use structured logging with correlation IDs
logger.Info("Request processed",
    "request_id", requestID,
    "provider", provider,
    "model", model,
    "latency_ms", latency.Milliseconds(),
    "tokens", usage.TotalTokens,
    "cost_usd", cost.USD,
)
```

### Loki Configuration

```yaml
# loki-config.yml
auth_enabled: false

server:
  http_listen_port: 3100

ingester:
  lifecycler:
    address: 127.0.0.1
    ring:
      kvstore:
        store: inmemory
      replication_factor: 1

schema_config:
  configs:
    - from: 2020-10-24
      store: boltdb-shipper
      object_store: filesystem
      schema: v11
      index:
        prefix: index_
        period: 24h

storage_config:
  boltdb_shipper:
    active_index_directory: /loki/boltdb-shipper-active
    cache_location: /loki/boltdb-shipper-cache
    shared_store: filesystem
  filesystem:
    directory: /loki/chunks
```

## Production Deployment

### Kubernetes Monitoring

```yaml
# monitoring-namespace.yaml
apiVersion: v1
kind: Namespace
metadata:
  name: monitoring
---
# prometheus-deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: prometheus
  namespace: monitoring
spec:
  replicas: 1
  selector:
    matchLabels:
      app: prometheus
  template:
    metadata:
      labels:
        app: prometheus
    spec:
      containers:
      - name: prometheus
        image: prom/prometheus:latest
        ports:
        - containerPort: 9090
        volumeMounts:
        - name: config
          mountPath: /etc/prometheus
        - name: storage
          mountPath: /prometheus
      volumes:
      - name: config
        configMap:
          name: prometheus-config
      - name: storage
        persistentVolumeClaim:
          claimName: prometheus-storage
```

### Cloud Monitoring

#### AWS CloudWatch

```go
// Export metrics to CloudWatch
import "github.com/aws/aws-sdk-go/service/cloudwatch"

func (m *MetricsCollector) ExportToCloudWatch() {
    // Export custom metrics to CloudWatch
    svc := cloudwatch.New(session.New())
    
    _, err := svc.PutMetricData(&cloudwatch.PutMetricDataInput{
        Namespace: aws.String("GoAIGateway"),
        MetricData: []*cloudwatch.MetricDatum{
            {
                MetricName: aws.String("RequestRate"),
                Value:      aws.Float64(requestRate),
                Unit:       aws.String("Count/Second"),
            },
        },
    })
}
```

#### Google Cloud Monitoring

```go
// Export to Google Cloud Monitoring
import "cloud.google.com/go/monitoring/apiv3/v2"

func (m *MetricsCollector) ExportToGCP() {
    ctx := context.Background()
    client, err := monitoring.NewMetricClient(ctx)
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    // Create custom metrics
    req := &monitoringpb.CreateTimeSeriesRequest{
        Name: "projects/your-project-id",
        TimeSeries: []*monitoringpb.TimeSeries{
            {
                Metric: &metricpb.Metric{
                    Type: "custom.googleapis.com/go_ai_gateway/request_rate",
                },
                Points: []*monitoringpb.Point{
                    {
                        Value: &monitoringpb.TypedValue{
                            Value: &monitoringpb.TypedValue_DoubleValue{
                                DoubleValue: requestRate,
                            },
                        },
                    },
                },
            },
        },
    }

    err = client.CreateTimeSeries(ctx, req)
}
```

## Best Practices

### Metrics Collection

1. **Use appropriate metric types**: Counters for totals, Gauges for current values, Histograms for distributions
2. **Limit cardinality**: Avoid high-cardinality labels that can explode metric storage
3. **Consistent labeling**: Use consistent label names across metrics
4. **Meaningful names**: Use descriptive metric names with units

### Dashboard Design

1. **Start with overview**: Show key metrics at the top
2. **Drill-down capability**: Allow users to explore details
3. **Consistent time ranges**: Use consistent time windows across panels
4. **Appropriate visualizations**: Choose the right chart type for each metric

### Alerting Strategy

1. **Alert on symptoms**: Focus on user-facing issues
2. **Avoid alert fatigue**: Set appropriate thresholds and timing
3. **Actionable alerts**: Include context and next steps
4. **Test alerts**: Regularly test alert delivery and response

This monitoring setup provides comprehensive observability for the Go AI SDK Gateway, enabling proactive issue detection and performance optimization.