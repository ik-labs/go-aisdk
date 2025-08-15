# Deployment Guide

This guide covers deploying the Go AI SDK Gateway to various platforms with PaaS-friendly configuration.

## Quick Start

The gateway is designed as a single static binary with embedded default configurations, making it easy to deploy to any platform that supports Go applications or Docker containers.

### Prerequisites

- Go 1.23+ (for building from source)
- Docker (for containerized deployment)
- Provider API keys (OpenAI, Anthropic, etc.)

### Build Options

```bash
# Build for current platform
make build

# Build static binary for Linux (recommended for production)
make build-static

# Build for multiple platforms
make build-all

# Build Docker image
make docker-build
```

## Platform-Specific Deployment

### DigitalOcean App Platform

DigitalOcean App Platform provides excellent support for Go applications with automatic HTTPS, load balancing, and managed databases.

#### Method 1: Direct Go Deployment

1. **Create App Spec** (`deploy/digitalocean/app.yaml`):

```yaml
name: go-ai-sdk-gateway
services:
- name: gateway
  source_dir: /
  github:
    repo: your-username/go-ai-sdk
    branch: main
  run_command: ./bin/gateway
  build_command: make build-static
  environment_slug: go
  instance_count: 1
  instance_size_slug: basic-xxs
  http_port: 8080
  health_check:
    http_path: /live
  envs:
  - key: PORT
    scope: RUN_TIME
    type: GENERAL
  - key: GATEWAY_HMAC_KEY
    value: your-secure-hmac-key-here
    scope: RUN_TIME
    type: SECRET
  - key: GATEWAY_JWT_SECRET
    value: your-secure-jwt-secret-here
    scope: RUN_TIME
    type: SECRET
  - key: OPENAI_API_KEY
    value: your-openai-key
    scope: RUN_TIME
    type: SECRET
  - key: LOG_LEVEL
    value: info
    scope: RUN_TIME
    type: GENERAL
  - key: METRICS_ENABLED
    value: "true"
    scope: RUN_TIME
    type: GENERAL
```

2. **Deploy using doctl**:

```bash
# Install doctl and authenticate
doctl apps create --spec deploy/digitalocean/app.yaml

# Or deploy via web interface
# Upload the app.yaml file in the DigitalOcean control panel
```

#### Method 2: Docker Deployment

```yaml
name: go-ai-sdk-gateway-docker
services:
- name: gateway
  source_dir: /
  dockerfile_path: Dockerfile
  github:
    repo: your-username/go-ai-sdk
    branch: main
  instance_count: 1
  instance_size_slug: basic-xxs
  http_port: 8080
  health_check:
    http_path: /live
  envs:
  # ... same environment variables as above
```

### Railway

Railway provides zero-configuration deployments with automatic HTTPS and environment management.

#### Deployment Steps

1. **Connect Repository**:
   - Visit [railway.app](https://railway.app)
   - Connect your GitHub repository
   - Railway will auto-detect the Go application

2. **Configure Environment Variables**:
   ```bash
   # Using Railway CLI
   railway login
   railway link
   
   # Set environment variables
   railway variables set GATEWAY_HMAC_KEY="your-secure-hmac-key-here"
   railway variables set GATEWAY_JWT_SECRET="your-secure-jwt-secret-here"
   railway variables set OPENAI_API_KEY="your-openai-key"
   railway variables set LOG_LEVEL="info"
   ```

3. **Deploy**:
   ```bash
   railway up
   ```

#### Railway Configuration (`railway.toml`)

```toml
[build]
builder = "NIXPACKS"
buildCommand = "make build-static"

[deploy]
startCommand = "./bin/gateway"
healthcheckPath = "/live"
healthcheckTimeout = 300
restartPolicyType = "ON_FAILURE"
restartPolicyMaxRetries = 10
```

### Heroku

Heroku deployment using buildpacks with the included Procfile.

#### Deployment Steps

1. **Create Heroku App**:
   ```bash
   heroku create your-app-name
   heroku buildpacks:set heroku/go
   ```

2. **Configure Environment Variables**:
   ```bash
   heroku config:set GATEWAY_HMAC_KEY="your-secure-hmac-key-here"
   heroku config:set GATEWAY_JWT_SECRET="your-secure-jwt-secret-here"
   heroku config:set OPENAI_API_KEY="your-openai-key"
   heroku config:set LOG_LEVEL="info"
   ```

3. **Deploy**:
   ```bash
   git push heroku main
   ```

### Fly.io

Fly.io provides global deployment with excellent Docker support.

#### Configuration (`fly.toml`)

```toml
app = "go-ai-sdk-gateway"
primary_region = "dfw"

[build]
  dockerfile = "Dockerfile"

[http_service]
  internal_port = 8080
  force_https = true
  auto_stop_machines = true
  auto_start_machines = true
  min_machines_running = 0
  processes = ["app"]

[[http_service.checks]]
  interval = "15s"
  grace_period = "5s"
  method = "GET"
  path = "/live"
  protocol = "http"
  timeout = "10s"

[env]
  LOG_LEVEL = "info"
  METRICS_ENABLED = "true"

[[vm]]
  cpu_kind = "shared"
  cpus = 1
  memory_mb = 256
```

#### Deployment Steps

```bash
# Install flyctl and authenticate
flyctl auth login

# Initialize and deploy
flyctl launch
flyctl secrets set GATEWAY_HMAC_KEY="your-secure-hmac-key-here"
flyctl secrets set GATEWAY_JWT_SECRET="your-secure-jwt-secret-here"
flyctl secrets set OPENAI_API_KEY="your-openai-key"
flyctl deploy
```

### Google Cloud Run

Serverless deployment with automatic scaling and HTTPS.

#### Deployment Steps

1. **Build and Push Container**:
   ```bash
   # Build for Cloud Run
   docker build -t gcr.io/your-project/go-ai-sdk-gateway .
   docker push gcr.io/your-project/go-ai-sdk-gateway
   ```

2. **Deploy to Cloud Run**:
   ```bash
   gcloud run deploy go-ai-sdk-gateway \
     --image gcr.io/your-project/go-ai-sdk-gateway \
     --platform managed \
     --region us-central1 \
     --allow-unauthenticated \
     --port 8080 \
     --memory 512Mi \
     --cpu 1 \
     --max-instances 10 \
     --set-env-vars LOG_LEVEL=info,METRICS_ENABLED=true \
     --set-secrets GATEWAY_HMAC_KEY=gateway-hmac-key:latest,GATEWAY_JWT_SECRET=gateway-jwt-secret:latest,OPENAI_API_KEY=openai-key:latest
   ```

### AWS App Runner

Fully managed container service with automatic scaling.

#### Configuration (`apprunner.yaml`)

```yaml
version: 1.0
runtime: docker
build:
  commands:
    build:
      - echo "Build completed"
run:
  runtime-version: latest
  command: /gateway
  network:
    port: 8080
    env: PORT
  env:
    - name: LOG_LEVEL
      value: info
    - name: METRICS_ENABLED
      value: "true"
```

## Environment Configuration

### Required Environment Variables

| Variable | Description | Example |
|----------|-------------|---------|
| `GATEWAY_HMAC_KEY` | HMAC secret for server authentication | `your-secure-32-char-key` |
| `GATEWAY_JWT_SECRET` | JWT secret for browser authentication | `your-secure-32-char-key` |
| `OPENAI_API_KEY` | OpenAI API key | `sk-...` |

### Optional Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | HTTP server port |
| `LOG_LEVEL` | `info` | Logging level |
| `AUTH_ENABLED` | `true` | Enable authentication |
| `CORS_ENABLED` | `false` | Enable CORS for browsers |
| `CACHE_ENABLED` | `true` | Enable response caching |
| `METRICS_ENABLED` | `true` | Enable Prometheus metrics |

### Security Configuration

For production deployments:

1. **Generate Secure Keys**:
   ```bash
   # Generate HMAC key (32+ characters)
   openssl rand -base64 32
   
   # Generate JWT secret (32+ characters)
   openssl rand -base64 32
   ```

2. **Use Platform Secret Management**:
   - DigitalOcean: App Platform secrets
   - Railway: Environment variables (encrypted)
   - Heroku: Config vars
   - Fly.io: `flyctl secrets`
   - Google Cloud: Secret Manager
   - AWS: Parameter Store or Secrets Manager

3. **Enable HTTPS**:
   Most PaaS platforms handle HTTPS automatically. For custom deployments:
   ```bash
   TLS_ENABLED=true
   TLS_CERT_FILE=/path/to/cert.pem
   TLS_KEY_FILE=/path/to/key.pem
   ```

## Health Checks and Monitoring

### Health Endpoints

- `/live` - Liveness probe (always returns 200)
- `/ready` - Readiness probe (returns 200 when config loaded)
- `/metrics` - Prometheus metrics

### Monitoring Setup

1. **Prometheus Metrics**:
   ```yaml
   # prometheus.yml
   scrape_configs:
   - job_name: 'go-ai-sdk-gateway'
     static_configs:
     - targets: ['your-gateway-url:8080']
     metrics_path: '/metrics'
   ```

2. **Grafana Dashboard**:
   Import the provided dashboard from `deploy/grafana/dashboard.json`

3. **Alerting Rules**:
   ```yaml
   # alerts.yml
   groups:
   - name: gateway
     rules:
     - alert: GatewayDown
       expr: up{job="go-ai-sdk-gateway"} == 0
       for: 1m
       labels:
         severity: critical
       annotations:
         summary: "Gateway is down"
   ```

## Scaling and Performance

### Horizontal Scaling

The gateway is stateless and can be horizontally scaled:

```bash
# DigitalOcean App Platform
doctl apps update your-app-id --spec app.yaml  # Update instance_count

# Railway
railway scale --replicas 3

# Google Cloud Run
gcloud run services update go-ai-sdk-gateway --max-instances 10
```

### Performance Tuning

1. **Memory Settings**:
   - Minimum: 256MB
   - Recommended: 512MB-1GB
   - High traffic: 2GB+

2. **CPU Settings**:
   - Minimum: 0.5 vCPU
   - Recommended: 1 vCPU
   - High traffic: 2+ vCPU

3. **Environment Variables**:
   ```bash
   # Increase concurrent streams for high traffic
   DEFAULT_CONCURRENT_STREAMS=500
   
   # Adjust cache settings
   CACHE_TTL=30m
   
   # Enable Redis for distributed caching
   CACHE_BACKEND=redis
   REDIS_URL=redis://your-redis-instance
   ```

## Troubleshooting

### Common Issues

1. **Configuration Validation Errors**:
   ```bash
   # Check configuration
   ./gateway --version
   
   # Validate environment
   make env-check
   ```

2. **Authentication Issues**:
   - Ensure HMAC/JWT keys are at least 32 characters
   - Check clock synchronization for HMAC
   - Verify API keys are valid

3. **CORS Issues**:
   ```bash
   # Enable CORS for development
   CORS_ENABLED=true
   CORS_ALLOWED_ORIGINS=http://localhost:3000
   ```

4. **Memory Issues**:
   - Increase platform memory limits
   - Enable Redis caching to reduce memory usage
   - Monitor `/metrics` endpoint for memory usage

### Logs and Debugging

1. **Enable Debug Logging**:
   ```bash
   LOG_LEVEL=debug
   ```

2. **Check Platform Logs**:
   ```bash
   # Railway
   railway logs
   
   # Heroku
   heroku logs --tail
   
   # DigitalOcean
   doctl apps logs your-app-id
   ```

3. **Health Check Debugging**:
   ```bash
   curl https://your-gateway-url/live
   curl https://your-gateway-url/ready
   curl https://your-gateway-url/metrics
   ```

## Security Best Practices

1. **API Key Management**:
   - Use platform secret management
   - Rotate keys regularly
   - Never commit keys to version control

2. **Network Security**:
   - Enable HTTPS (handled by most PaaS platforms)
   - Restrict CORS origins to specific domains
   - Use private networking when available

3. **Monitoring**:
   - Monitor authentication failures
   - Set up alerts for unusual traffic patterns
   - Track API usage and costs

4. **Updates**:
   - Keep dependencies updated
   - Monitor security advisories
   - Use automated security scanning

## Cost Optimization

1. **Auto-scaling**:
   - Configure minimum instances to 0 for low traffic
   - Set appropriate maximum instances

2. **Caching**:
   - Enable response caching to reduce API calls
   - Use Redis for distributed caching

3. **Resource Sizing**:
   - Start with minimal resources and scale up
   - Monitor actual usage vs allocated resources

4. **Provider Selection**:
   - Configure routing policies for cost optimization
   - Use budget limits to prevent overspending