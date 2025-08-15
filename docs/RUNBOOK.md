# Operational Runbook

This runbook provides step-by-step procedures for common operational scenarios and troubleshooting.

## Table of Contents

- [Service Health Checks](#service-health-checks)
- [Common Issues](#common-issues)
- [Performance Troubleshooting](#performance-troubleshooting)
- [Security Incidents](#security-incidents)
- [Scaling Operations](#scaling-operations)
- [Maintenance Procedures](#maintenance-procedures)
- [Monitoring and Alerting](#monitoring-and-alerting)

## Service Health Checks

### Quick Health Check

```bash
# Check if service is responding
curl -f https://your-gateway-url/live

# Check if service is ready (config loaded)
curl -f https://your-gateway-url/ready

# Check metrics endpoint
curl -s https://your-gateway-url/metrics | head -20
```

### Detailed Health Assessment

```bash
# Check version and build info
curl -s https://your-gateway-url/live | jq '.'

# Test a simple chat request (requires auth)
curl -X POST https://your-gateway-url/v1/chat \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-jwt-token" \
  -d '{
    "messages": [{"role": "user", "content": "Hello"}],
    "model": "openai:gpt-4o-mini",
    "max_tokens": 10
  }'

# Test streaming endpoint
curl -X POST https://your-gateway-url/v1/stream \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-jwt-token" \
  -H "Accept: text/event-stream" \
  -d '{
    "messages": [{"role": "user", "content": "Hello"}],
    "model": "openai:gpt-4o-mini",
    "max_tokens": 10
  }'
```

## Common Issues

### Issue: Service Not Starting

**Symptoms:**
- Health checks failing
- Container/process exits immediately
- "Configuration validation failed" errors

**Diagnosis:**
```bash
# Check logs for startup errors
# Railway
railway logs

# Heroku
heroku logs --tail

# DigitalOcean
doctl apps logs your-app-id

# Docker
docker logs container-name
```

**Resolution:**
1. **Check Environment Variables:**
   ```bash
   # Verify required secrets are set
   echo $GATEWAY_HMAC_KEY | wc -c  # Should be 32+ characters
   echo $GATEWAY_JWT_SECRET | wc -c  # Should be 32+ characters
   ```

2. **Validate Configuration:**
   ```bash
   # Test configuration locally
   make env-check
   
   # Or run validation manually
   ./bin/gateway --version
   ```

3. **Check Provider API Keys:**
   ```bash
   # Test OpenAI key
   curl -H "Authorization: Bearer $OPENAI_API_KEY" \
     https://api.openai.com/v1/models
   
   # Test Anthropic key
   curl -H "x-api-key: $ANTHROPIC_API_KEY" \
     https://api.anthropic.com/v1/messages \
     -X POST -d '{"model":"claude-3-haiku-20240307","max_tokens":1,"messages":[{"role":"user","content":"hi"}]}'
   ```

### Issue: High Error Rate

**Symptoms:**
- Increased 5xx responses
- Provider timeout errors
- Authentication failures

**Diagnosis:**
```bash
# Check error metrics
curl -s https://your-gateway-url/metrics | grep llm_errors_total

# Check recent logs for error patterns
# Look for specific error codes and providers
```

**Resolution:**
1. **Provider Issues:**
   ```bash
   # Check provider status pages
   # OpenAI: https://status.openai.com/
   # Anthropic: https://status.anthropic.com/
   
   # Test provider connectivity
   curl -I https://api.openai.com/v1/models
   curl -I https://api.anthropic.com/v1/messages
   ```

2. **Rate Limiting:**
   ```bash
   # Check if hitting rate limits
   curl -s https://your-gateway-url/metrics | grep rate_limited
   
   # Adjust concurrent streams if needed
   # Set DEFAULT_CONCURRENT_STREAMS to lower value
   ```

3. **Authentication Issues:**
   ```bash
   # Verify HMAC/JWT configuration
   # Check clock synchronization (important for HMAC)
   date -u
   
   # Test token generation
   # Use your client library to generate a test token
   ```

### Issue: High Latency

**Symptoms:**
- Slow response times
- Timeouts
- Poor user experience

**Diagnosis:**
```bash
# Check latency metrics
curl -s https://your-gateway-url/metrics | grep llm_latency

# Test response times
time curl -X POST https://your-gateway-url/v1/chat \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-jwt-token" \
  -d '{"messages":[{"role":"user","content":"Hello"}],"model":"openai:gpt-4o-mini","max_tokens":10}'
```

**Resolution:**
1. **Check Provider Performance:**
   ```bash
   # Test direct provider latency
   time curl -X POST https://api.openai.com/v1/chat/completions \
     -H "Authorization: Bearer $OPENAI_API_KEY" \
     -H "Content-Type: application/json" \
     -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Hello"}],"max_tokens":10}'
   ```

2. **Optimize Routing:**
   ```bash
   # Switch to faster models in routing policy
   # Update DEFAULT_ROUTING_POLICY to use faster models
   # Consider geographic routing (use providers closer to users)
   ```

3. **Scale Resources:**
   ```bash
   # Increase instance size/memory
   # Add more replicas
   # Enable caching if not already enabled
   ```

### Issue: Memory Issues

**Symptoms:**
- Out of memory errors
- Container restarts
- Slow performance

**Diagnosis:**
```bash
# Check memory metrics
curl -s https://your-gateway-url/metrics | grep go_memstats

# Check platform memory usage
# Railway: Check metrics in dashboard
# Heroku: heroku ps
# DigitalOcean: Check app metrics
```

**Resolution:**
1. **Enable Redis Caching:**
   ```bash
   # Reduce memory usage by using external cache
   CACHE_BACKEND=redis
   REDIS_URL=redis://your-redis-instance
   ```

2. **Adjust Limits:**
   ```bash
   # Reduce concurrent streams
   DEFAULT_CONCURRENT_STREAMS=100
   
   # Reduce cache size if using memory backend
   # This is handled in configuration
   ```

3. **Scale Up:**
   ```bash
   # Increase memory allocation
   # Platform-specific scaling commands
   ```

## Performance Troubleshooting

### High CPU Usage

**Investigation:**
```bash
# Check CPU metrics
curl -s https://your-gateway-url/metrics | grep process_cpu

# Look for CPU-intensive operations in logs
# Check for excessive JSON parsing or validation
```

**Resolution:**
- Reduce concurrent streams
- Enable caching to reduce computation
- Scale horizontally instead of vertically

### Memory Leaks

**Investigation:**
```bash
# Monitor memory growth over time
curl -s https://your-gateway-url/metrics | grep go_memstats_alloc_bytes

# Check for goroutine leaks
curl -s https://your-gateway-url/metrics | grep go_goroutines
```

**Resolution:**
- Restart service as immediate fix
- Check for unclosed streams or connections
- Review recent code changes
- Enable debug logging to identify leak source

### Cache Performance

**Investigation:**
```bash
# Check cache hit rate
curl -s https://your-gateway-url/metrics | grep cache_hits

# Monitor cache size and evictions
curl -s https://your-gateway-url/metrics | grep cache_size
```

**Optimization:**
```bash
# Increase cache TTL for stable responses
CACHE_TTL=2h

# Switch to Redis for better performance
CACHE_BACKEND=redis

# Adjust cache size based on memory availability
```

## Security Incidents

### Suspected API Key Compromise

**Immediate Actions:**
1. **Rotate Compromised Keys:**
   ```bash
   # Generate new keys
   openssl rand -base64 32  # For HMAC/JWT secrets
   
   # Update environment variables immediately
   # Platform-specific commands to update secrets
   ```

2. **Check Access Logs:**
   ```bash
   # Look for unusual patterns
   # Check for requests from unexpected IPs
   # Monitor for unusual usage patterns
   ```

3. **Revoke Provider Keys:**
   ```bash
   # Revoke and regenerate provider API keys
   # OpenAI: https://platform.openai.com/api-keys
   # Anthropic: https://console.anthropic.com/
   ```

### Unusual Traffic Patterns

**Investigation:**
```bash
# Check request patterns
curl -s https://your-gateway-url/metrics | grep llm_requests_total

# Look for:
# - Sudden spikes in traffic
# - Requests from unusual geographic locations
# - Unusual model usage patterns
```

**Response:**
1. **Enable Rate Limiting:**
   ```bash
   # Reduce concurrent streams temporarily
   DEFAULT_CONCURRENT_STREAMS=50
   
   # Implement stricter quotas
   DEFAULT_DAILY_QUOTA=1000
   ```

2. **Block Suspicious IPs:**
   ```bash
   # Use platform-specific IP blocking
   # Or implement upstream firewall rules
   ```

### Data Breach Response

**Immediate Actions:**
1. **Assess Scope:**
   - Check what data might have been accessed
   - Review logs for unauthorized access
   - Identify affected users/tenants

2. **Contain Breach:**
   - Rotate all secrets immediately
   - Temporarily disable affected features
   - Enable additional logging

3. **Notify Stakeholders:**
   - Follow incident response procedures
   - Notify affected users if required
   - Document timeline and actions taken

## Scaling Operations

### Horizontal Scaling

**DigitalOcean App Platform:**
```bash
# Update app spec with higher instance count
# Edit deploy/digitalocean/app.yaml
instance_count: 3

# Apply changes
doctl apps update your-app-id --spec deploy/digitalocean/app.yaml
```

**Railway:**
```bash
# Scale replicas
railway scale --replicas 3
```

**Heroku:**
```bash
# Scale dynos
heroku ps:scale web=3
```

### Vertical Scaling

**Resource Increases:**
```bash
# Increase memory/CPU allocation
# Platform-specific commands to change instance size
```

**Configuration Adjustments:**
```bash
# Increase concurrent streams for larger instances
DEFAULT_CONCURRENT_STREAMS=500

# Adjust timeouts for better resource utilization
REQUEST_TIMEOUT=60s
```

### Auto-scaling Setup

**DigitalOcean:**
```yaml
# In app.yaml
autoscaling:
  min_instance_count: 1
  max_instance_count: 5
  metrics:
  - type: cpu
    value:
      average_utilization: 70
```

**Google Cloud Run:**
```bash
gcloud run services update go-ai-sdk-gateway \
  --min-instances=1 \
  --max-instances=10 \
  --cpu-utilization=70
```

## Maintenance Procedures

### Planned Maintenance

**Pre-maintenance:**
1. **Notify Users:**
   ```bash
   # Update status page
   # Send notifications to API users
   ```

2. **Backup Configuration:**
   ```bash
   # Export current environment variables
   # Save current routing policies
   # Document current scaling settings
   ```

**During Maintenance:**
1. **Rolling Updates:**
   ```bash
   # Use platform-specific rolling update features
   # Test each instance before proceeding
   ```

2. **Monitor Health:**
   ```bash
   # Continuously check health endpoints
   # Monitor error rates during deployment
   ```

**Post-maintenance:**
1. **Verify Functionality:**
   ```bash
   # Run comprehensive health checks
   # Test all major features
   # Verify metrics collection
   ```

### Emergency Maintenance

**Rollback Procedures:**
```bash
# Platform-specific rollback commands
# Railway
railway rollback

# Heroku
heroku rollback

# DigitalOcean
doctl apps create-deployment your-app-id --force-rebuild
```

**Communication:**
```bash
# Update status page immediately
# Notify users of issues and resolution timeline
# Provide regular updates during incident
```

## Monitoring and Alerting

### Key Metrics to Monitor

1. **Service Health:**
   - Uptime/availability
   - Response time (p95, p99)
   - Error rate

2. **Resource Usage:**
   - CPU utilization
   - Memory usage
   - Active connections

3. **Business Metrics:**
   - Request volume
   - Token usage
   - Cost per request
   - Cache hit rate

### Alert Thresholds

**Critical Alerts:**
```yaml
# Service down
up{job="go-ai-sdk-gateway"} == 0

# High error rate (>5%)
rate(llm_errors_total[5m]) / rate(llm_requests_total[5m]) > 0.05

# High latency (p95 > 2s)
histogram_quantile(0.95, rate(llm_latency_seconds_bucket[5m])) > 2
```

**Warning Alerts:**
```yaml
# High CPU usage (>80%)
rate(process_cpu_seconds_total[5m]) > 0.8

# High memory usage (>80%)
go_memstats_alloc_bytes / go_memstats_sys_bytes > 0.8

# Low cache hit rate (<50%)
rate(llm_cache_hits_total[5m]) / (rate(llm_cache_hits_total[5m]) + rate(llm_cache_misses_total[5m])) < 0.5
```

### Alerting Channels

**Setup Examples:**
```yaml
# Slack integration
webhook_configs:
- url: 'https://hooks.slack.com/services/YOUR/SLACK/WEBHOOK'
  channel: '#alerts'
  title: 'Go AI SDK Gateway Alert'

# Email notifications
email_configs:
- to: 'ops-team@yourcompany.com'
  subject: 'Gateway Alert: {{ .GroupLabels.alertname }}'

# PagerDuty integration
pagerduty_configs:
- routing_key: 'your-pagerduty-integration-key'
  description: 'Gateway Alert: {{ .GroupLabels.alertname }}'
```

### Log Analysis

**Common Log Queries:**
```bash
# Find authentication failures
grep "auth_failed" logs.json | jq '.timestamp, .error'

# Find slow requests
grep "latency" logs.json | jq 'select(.latency_ms > 2000)'

# Find provider errors
grep "provider_unavailable" logs.json | jq '.provider, .error'

# Find rate limiting events
grep "rate_limited" logs.json | jq '.tenant, .timestamp'
```

**Log Aggregation Setup:**
```yaml
# Example Fluentd configuration
<source>
  @type tail
  path /var/log/gateway/*.log
  pos_file /var/log/fluentd/gateway.log.pos
  tag gateway
  format json
</source>

<match gateway>
  @type elasticsearch
  host elasticsearch.yourcompany.com
  port 9200
  index_name gateway-logs
</match>
```

## Emergency Contacts

**On-call Rotation:**
- Primary: [Contact Info]
- Secondary: [Contact Info]
- Escalation: [Contact Info]

**Vendor Contacts:**
- Platform Support: [Platform-specific support channels]
- Provider Support: [OpenAI, Anthropic support channels]

**Internal Contacts:**
- Engineering Lead: [Contact Info]
- DevOps Team: [Contact Info]
- Security Team: [Contact Info]