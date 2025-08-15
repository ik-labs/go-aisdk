# Monitoring and Observability Guide

This guide covers setting up comprehensive monitoring and observability for the Go AI SDK Gateway.

## Overview

The gateway provides three main observability features:
- **Metrics**: Prometheus-compatible metrics for monitoring performance and usage
- **Logging**: Structured JSON logs with PII redaction
- **Tracing**: OpenTelemetry distributed tracing for request flow analysis

## Metrics

### Available Metrics

The gateway exposes the following metrics at `/metrics`:

#### Request Metrics
```
# Total requests by provider, model, and route
llm_requests_total{provider="openai",model="gpt-4o-mini",route="balanced",tenant="default"}

# Request latency histogram
llm_latency_seconds_bucket{provider="openai",model="gpt-4o-mini",le="0.1"}
llm_latency_seconds_sum{provider="openai",model="gpt-4o-mini"}
llm_latency_seconds_count{provider="openai",model="gpt-4o-mini"}

# Error counts by error code and provider
llm_errors_total{code="rate_limited",provider="openai"}
```

#### Token and Cost Metrics
```
# Token usage by role (prompt/completion) and provider
llm_tokens_total{role="prompt",provider="openai"}
llm_tokens_total{role="completion",provider="openai"}

# Cost tracking in USD
llm_cost_usd{provider="openai",model="gpt-4o-mini"}
```

#### System Metrics
```
# Active streaming connections
llm_active_streams{tenant="default"}

# Request queue depth
queue_depth

# Cache performance
llm_cache_hits_total{tenant="default"}
llm_cache_misses_total{tenant="default"}
```

#### Standard Go Metrics
```
# Memory usage
go_memstats_alloc_bytes
go_memstats_sys_bytes

# Goroutines
go_goroutines

# GC stats
go_gc_duration_seconds
```

### Prometheus Configuration

Create a `prometheus.yml` configuration file:

```yaml
global:
  scrape_interval: 15s
  evaluation_interval: 15s

rule_files:
  - "alerts.yml"

scrape_configs:
  - job_name: 'go-ai-sdk-gateway'
    static_configs:
      - targets: ['your-gateway-url:8080']
    metrics_path: '/metrics'
    scrape_interval: 30s
    scrape_timeout: 10s
    
    # Optional: Add labels for environment
    relabel_configs:
      - target_label: environment
        replacement: production

alerting:
  alertmanagers:
    - static_configs:
        - targets:
          - alertmanager:9093

# Optional: Remote write to managed Prometheus
remote_write:
  - url: "https://your-managed-prometheus/api/v1/write"
    basic_auth:
      username: "your-username"
      password: "your-password"
```

### Grafana Dashboard Setup

1. **Import Dashboard**:
   - Use the provided `deploy/grafana/dashboard.json`
   - Or create custom dashboards with the metrics above

2. **Key Panels to Include**:
   - Request rate and error rate
   - Response latency (p50, p95, p99)
   - Active connections and queue depth
   - Token usage and cost tracking
   - Cache hit rate
   - System resource usage

3. **Dashboard Variables**:
   ```
   $provider: Query = label_values(llm_requests_total, provider)
   $model: Query = label_values(llm_requests_total{provider="$provider"}, model)
   $tenant: Query = label_values(llm_requests_total, tenant)
   ```

## Logging

### Log Structure

The gateway produces structured JSON logs with the following fields:

```json
{
  "timestamp": "2024-01-15T10:30:45Z",
  "level": "info",
  "msg": "Request completed",
  "request_id": "req_123456",
  "route_id": "route_789",
  "provider": "openai",
  "model": "gpt-4o-mini",
  "tenant": "default",
  "latency_ms": 1250,
  "tokens": {
    "prompt": 45,
    "completion": 123
  },
  "cost_usd": 0.002,
  "error": null
}
```

### Log Levels

- **DEBUG**: Detailed execution flow (development only)
- **INFO**: Normal operations, request completions
- **WARN**: Recoverable errors, degraded performance
- **ERROR**: Serious errors requiring attention

### PII Redaction

The gateway automatically redacts sensitive information:
- API keys and bearer tokens
- Email addresses
- Phone numbers
- Credit card numbers
- Custom patterns (configurable)

### Log Aggregation

#### ELK Stack Setup

1. **Filebeat Configuration** (`filebeat.yml`):
```yaml
filebeat.inputs:
- type: log
  enabled: true
  paths:
    - /var/log/gateway/*.log
  json.keys_under_root: true
  json.add_error_key: true

output.elasticsearch:
  hosts: ["elasticsearch:9200"]
  index: "gateway-logs-%{+yyyy.MM.dd}"

setup.template.name: "gateway-logs"
setup.template.pattern: "gateway-logs-*"
```

2. **Logstash Configuration** (`logstash.conf`):
```ruby
input {
  beats {
    port => 5044
  }
}

filter {
  if [level] == "error" {
    mutate {
      add_tag => ["error"]
    }
  }
  
  # Parse latency for analysis
  if [latency_ms] {
    mutate {
      convert => { "latency_ms" => "integer" }
    }
  }
}

output {
  elasticsearch {
    hosts => ["elasticsearch:9200"]
    index => "gateway-logs-%{+YYYY.MM.dd}"
  }
}
```

3. **Kibana Dashboards**:
   - Create index pattern: `gateway-logs-*`
   - Build visualizations for error rates, latency distribution
   - Set up alerts for error spikes

#### Fluentd Setup

```yaml
<source>
  @type tail
  path /var/log/gateway/*.log
  pos_file /var/log/fluentd/gateway.log.pos
  tag gateway
  format json
  time_key timestamp
  time_format %Y-%m-%dT%H:%M:%SZ
</source>

<filter gateway>
  @type record_transformer
  <record>
    hostname "#{Socket.gethostname}"
    environment "#{ENV['APP_ENV'] || 'production'}"
  </record>
</filter>

<match gateway>
  @type elasticsearch
  host elasticsearch.yourcompany.com
  port 9200
  index_name gateway-logs
  type_name _doc
  
  <buffer>
    @type file
    path /var/log/fluentd/buffer/gateway
    flush_mode interval
    flush_interval 10s
  </buffer>
</match>
```

## Distributed Tracing

### OpenTelemetry Setup

The gateway supports OpenTelemetry tracing with the following configuration:

```bash
# Enable tracing
TRACING_ENABLED=true
TRACING_ENDPOINT=https://jaeger.yourcompany.com/api/traces
TRACING_SERVICE_NAME=go-ai-sdk-gateway
TRACING_SAMPLE_RATE=0.1
```

### Trace Spans

The gateway creates spans for:
- **HTTP requests**: Full request lifecycle
- **Route decisions**: Policy evaluation and provider selection
- **Provider calls**: External API interactions
- **Tool dispatching**: Tool execution and validation
- **Cache operations**: Cache hits/misses and storage operations

### Jaeger Setup

1. **Docker Compose** (`docker-compose.jaeger.yml`):
```yaml
version: '3.8'
services:
  jaeger:
    image: jaegertracing/all-in-one:latest
    ports:
      - "16686:16686"
      - "14268:14268"
    environment:
      - COLLECTOR_OTLP_ENABLED=true
```

2. **Jaeger Query Examples**:
   - Find slow requests: `duration > 2s`
   - Find errors: `error=true`
   - Find specific provider calls: `provider=openai`

## Alerting

### Alert Manager Configuration

```yaml
global:
  smtp_smarthost: 'localhost:587'
  smtp_from: 'alerts@yourcompany.com'

route:
  group_by: ['alertname']
  group_wait: 10s
  group_interval: 10s
  repeat_interval: 1h
  receiver: 'web.hook'
  routes:
  - match:
      severity: critical
    receiver: 'pagerduty'
  - match:
      severity: warning
    receiver: 'slack'

receivers:
- name: 'web.hook'
  webhook_configs:
  - url: 'http://127.0.0.1:5001/'

- name: 'slack'
  slack_configs:
  - api_url: 'https://hooks.slack.com/services/YOUR/SLACK/WEBHOOK'
    channel: '#alerts'
    title: 'Gateway Alert'
    text: '{{ range .Alerts }}{{ .Annotations.summary }}{{ end }}'

- name: 'pagerduty'
  pagerduty_configs:
  - routing_key: 'your-pagerduty-integration-key'
    description: '{{ .GroupLabels.alertname }}: {{ .CommonAnnotations.summary }}'
```

### Key Alerts to Configure

1. **Service Availability**:
   - Gateway down
   - High error rate (>5%)
   - High latency (p95 > 2s)

2. **Resource Usage**:
   - High CPU (>80%)
   - High memory (>85%)
   - Too many goroutines (>1000)

3. **Business Metrics**:
   - Low cache hit rate (<30%)
   - High cost rate (>$10/hour)
   - Provider rate limiting

4. **Security**:
   - High authentication failures
   - Policy violations
   - Unusual traffic patterns

## Platform-Specific Monitoring

### DigitalOcean App Platform

```yaml
# In app.yaml
alerts:
- rule: CPU_UTILIZATION
  disabled: false
  spec:
    operator: GREATER_THAN
    value: 80
    window: FIVE_MINUTES
- rule: MEM_UTILIZATION
  disabled: false
  spec:
    operator: GREATER_THAN
    value: 80
    window: FIVE_MINUTES
```

### Railway

Railway provides built-in metrics and alerting:
- CPU and memory usage graphs
- Request volume and response time
- Error rate tracking
- Custom alerts via webhooks

### Heroku

```bash
# Add monitoring add-ons
heroku addons:create librato:development
heroku addons:create papertrail:choklad

# Configure log drains
heroku drains:add https://your-log-aggregator.com/drain
```

### Google Cloud Run

```bash
# Enable monitoring
gcloud run services update go-ai-sdk-gateway \
  --cpu-utilization=70 \
  --memory-utilization=80

# Create alerting policies
gcloud alpha monitoring policies create \
  --policy-from-file=alerting-policy.yaml
```

## Monitoring Best Practices

### 1. Golden Signals

Monitor the four golden signals:
- **Latency**: How long requests take
- **Traffic**: How many requests you're getting
- **Errors**: Rate of failed requests
- **Saturation**: How "full" your service is

### 2. SLI/SLO Definition

Define Service Level Indicators (SLIs) and Objectives (SLOs):

```yaml
SLIs:
  availability: "Percentage of successful requests"
  latency: "95th percentile response time"
  throughput: "Requests per second"

SLOs:
  availability: "99.9% of requests succeed"
  latency: "95% of requests complete within 1s"
  throughput: "Handle 1000 RPS sustained"
```

### 3. Alert Fatigue Prevention

- Use appropriate alert thresholds
- Implement alert escalation
- Group related alerts
- Provide clear runbook links
- Regular alert review and tuning

### 4. Capacity Planning

Monitor trends for:
- Request volume growth
- Resource usage patterns
- Cost trends
- Provider quota usage

### 5. Security Monitoring

Track security-related metrics:
- Authentication failure rates
- Unusual access patterns
- API key usage patterns
- Geographic request distribution

## Troubleshooting Common Issues

### High Memory Usage

1. **Check metrics**:
   ```bash
   curl -s https://your-gateway/metrics | grep go_memstats
   ```

2. **Enable memory profiling**:
   ```bash
   # Add to environment
   ENABLE_PPROF=true
   
   # Access profiles
   curl https://your-gateway/debug/pprof/heap > heap.prof
   go tool pprof heap.prof
   ```

### Cache Performance Issues

1. **Monitor cache metrics**:
   ```bash
   curl -s https://your-gateway/metrics | grep cache
   ```

2. **Analyze cache patterns**:
   - Check hit/miss ratios
   - Monitor cache size and evictions
   - Review TTL settings

### Provider Issues

1. **Check provider-specific metrics**:
   ```bash
   curl -s https://your-gateway/metrics | grep 'provider="openai"'
   ```

2. **Monitor error patterns**:
   - Rate limiting frequency
   - Timeout occurrences
   - Authentication failures

## Monitoring Checklist

- [ ] Prometheus scraping configured
- [ ] Grafana dashboards imported
- [ ] Alert rules configured
- [ ] Alert manager routing setup
- [ ] Log aggregation working
- [ ] Tracing enabled and collecting
- [ ] SLI/SLO definitions documented
- [ ] Runbooks created and linked
- [ ] On-call rotation established
- [ ] Regular monitoring review scheduled