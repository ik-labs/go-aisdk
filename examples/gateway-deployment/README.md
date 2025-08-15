# Gateway Deployment Examples

This directory contains deployment configurations and examples for deploying the Go AI SDK Gateway to various platforms.

## Deployment Options

- [DigitalOcean App Platform](#digitalocean-app-platform)
- [Railway](#railway)
- [Heroku](#heroku)
- [Docker](#docker)
- [Kubernetes](#kubernetes)

## DigitalOcean App Platform

### Configuration

Create `.do/app.yaml`:

```yaml
name: go-ai-gateway
services:
- name: gateway
  source_dir: /
  github:
    repo: your-org/go-ai-sdk
    branch: main
  run_command: ./gateway
  environment_slug: go
  instance_count: 2
  instance_size_slug: basic-xxs
  http_port: 8080
  
  envs:
  - key: PORT
    scope: RUN_TIME
    value: "8080"
  - key: OPENAI_API_KEY
    scope: RUN_TIME
    type: SECRET
  - key: ANTHROPIC_API_KEY
    scope: RUN_TIME
    type: SECRET
  - key: COHERE_API_KEY
    scope: RUN_TIME
    type: SECRET
  - key: HMAC_SECRET_KEY
    scope: RUN_TIME
    type: SECRET
  - key: JWT_SECRET_KEY
    scope: RUN_TIME
    type: SECRET
  - key: REDIS_URL
    scope: RUN_TIME
    type: SECRET
  - key: LOG_LEVEL
    scope: RUN_TIME
    value: "info"
  - key: CORS_ALLOWED_ORIGINS
    scope: RUN_TIME
    value: "https://your-app.com,https://staging.your-app.com"
  
  health_check:
    http_path: /ready
    initial_delay_seconds: 30
    period_seconds: 10
    timeout_seconds: 5
    success_threshold: 1
    failure_threshold: 3

databases:
- name: redis-cache
  engine: REDIS
  version: "7"
  size: basic-xxs
```

### Deployment Steps

1. **Prepare Repository**:
   ```bash
   # Ensure your repository has the correct structure
   git add .do/app.yaml
   git commit -m "Add DigitalOcean App Platform config"
   git push origin main
   ```

2. **Deploy via CLI**:
   ```bash
   # Install doctl
   snap install doctl
   doctl auth init
   
   # Create app
   doctl apps create .do/app.yaml
   
   # Monitor deployment
   doctl apps list
   doctl apps logs <app-id>
   ```

3. **Deploy via Web Console**:
   - Go to DigitalOcean Apps dashboard
   - Click "Create App"
   - Connect your GitHub repository
   - Select the branch and configure build settings
   - Set environment variables
   - Deploy

### Monitoring

```bash
# View logs
doctl apps logs <app-id> --follow

# Check app status
doctl apps get <app-id>

# Scale app
doctl apps update <app-id> --spec .do/app.yaml
```

## Railway

### Configuration

Create `railway.toml`:

```toml
[build]
builder = "NIXPACKS"

[deploy]
healthcheckPath = "/ready"
healthcheckTimeout = 30
restartPolicyType = "ON_FAILURE"
restartPolicyMaxRetries = 3

[env]
PORT = "8080"
```

### Deployment Steps

1. **Install Railway CLI**:
   ```bash
   npm install -g @railway/cli
   railway login
   ```

2. **Initialize Project**:
   ```bash
   railway init
   railway link
   ```

3. **Set Environment Variables**:
   ```bash
   railway variables set OPENAI_API_KEY=your-key
   railway variables set ANTHROPIC_API_KEY=your-key
   railway variables set HMAC_SECRET_KEY=your-secret
   railway variables set JWT_SECRET_KEY=your-secret
   railway variables set LOG_LEVEL=info
   railway variables set CORS_ALLOWED_ORIGINS="https://your-app.com"
   ```

4. **Deploy**:
   ```bash
   railway up
   ```

5. **Add Redis (Optional)**:
   ```bash
   railway add redis
   ```

### Custom Start Command

If you need a custom start command, create a `Procfile`:

```
web: ./gateway
```

## Heroku

### Configuration

Create `app.json`:

```json
{
  "name": "go-ai-gateway",
  "description": "Go AI SDK Gateway",
  "repository": "https://github.com/your-org/go-ai-sdk",
  "logo": "https://your-logo-url.com/logo.png",
  "keywords": ["ai", "llm", "gateway", "go"],
  "stack": "heroku-22",
  "buildpacks": [
    {
      "url": "heroku/go"
    }
  ],
  "env": {
    "OPENAI_API_KEY": {
      "description": "OpenAI API key",
      "required": true
    },
    "ANTHROPIC_API_KEY": {
      "description": "Anthropic API key",
      "required": false
    },
    "HMAC_SECRET_KEY": {
      "description": "HMAC secret for server authentication",
      "generator": "secret"
    },
    "JWT_SECRET_KEY": {
      "description": "JWT secret for browser tokens",
      "generator": "secret"
    },
    "LOG_LEVEL": {
      "description": "Log level",
      "value": "info"
    },
    "CORS_ALLOWED_ORIGINS": {
      "description": "Comma-separated list of allowed CORS origins",
      "required": false
    }
  },
  "addons": [
    {
      "plan": "heroku-redis:mini"
    }
  ],
  "formation": {
    "web": {
      "quantity": 1,
      "size": "basic"
    }
  }
}
```

Create `Procfile`:

```
web: ./gateway
release: echo "Release phase"
```

### Deployment Steps

1. **Deploy via Heroku CLI**:
   ```bash
   # Install Heroku CLI
   heroku login
   
   # Create app
   heroku create your-gateway-app
   
   # Set environment variables
   heroku config:set OPENAI_API_KEY=your-key
   heroku config:set HMAC_SECRET_KEY=$(openssl rand -hex 32)
   heroku config:set JWT_SECRET_KEY=$(openssl rand -hex 32)
   
   # Add Redis
   heroku addons:create heroku-redis:mini
   
   # Deploy
   git push heroku main
   ```

2. **Deploy via Heroku Button**:
   Add this to your README:
   ```markdown
   [![Deploy](https://www.herokucdn.com/deploy/button.svg)](https://heroku.com/deploy?template=https://github.com/your-org/go-ai-sdk)
   ```

### Monitoring

```bash
# View logs
heroku logs --tail

# Check app status
heroku ps

# Scale app
heroku ps:scale web=2

# Open app
heroku open
```

## Docker

### Dockerfile

```dockerfile
# Build stage
FROM golang:1.23-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

# Set working directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build \
    -a -installsuffix cgo \
    -ldflags '-extldflags "-static"' \
    -o gateway \
    cmd/gateway/main.go

# Final stage
FROM alpine:latest

# Install ca-certificates for HTTPS requests
RUN apk --no-cache add ca-certificates

# Create non-root user
RUN addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup

# Set working directory
WORKDIR /app

# Copy binary and configs from builder
COPY --from=builder /app/gateway .
COPY --from=builder /app/configs ./configs
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Change ownership to non-root user
RUN chown -R appuser:appgroup /app

# Switch to non-root user
USER appuser

# Expose port
EXPOSE 8080

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/ready || exit 1

# Run the application
CMD ["./gateway"]
```

### Docker Compose

Create `docker-compose.yml`:

```yaml
version: '3.8'

services:
  gateway:
    build: .
    ports:
      - "8080:8080"
    environment:
      - PORT=8080
      - OPENAI_API_KEY=${OPENAI_API_KEY}
      - ANTHROPIC_API_KEY=${ANTHROPIC_API_KEY}
      - HMAC_SECRET_KEY=${HMAC_SECRET_KEY}
      - JWT_SECRET_KEY=${JWT_SECRET_KEY}
      - REDIS_URL=redis://redis:6379
      - LOG_LEVEL=info
      - CORS_ALLOWED_ORIGINS=http://localhost:3000
    depends_on:
      - redis
    restart: unless-stopped
    healthcheck:
      test: ["CMD", "wget", "--no-verbose", "--tries=1", "--spider", "http://localhost:8080/ready"]
      interval: 30s
      timeout: 10s
      retries: 3
      start_period: 40s

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data
    restart: unless-stopped
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 30s
      timeout: 10s
      retries: 3

volumes:
  redis_data:
```

### Deployment Commands

```bash
# Build and run
docker-compose up -d

# View logs
docker-compose logs -f gateway

# Scale service
docker-compose up -d --scale gateway=3

# Stop services
docker-compose down
```

## Kubernetes

### Deployment Configuration

Create `k8s/deployment.yaml`:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: go-ai-gateway
  labels:
    app: go-ai-gateway
spec:
  replicas: 3
  selector:
    matchLabels:
      app: go-ai-gateway
  template:
    metadata:
      labels:
        app: go-ai-gateway
    spec:
      containers:
      - name: gateway
        image: your-registry/go-ai-gateway:latest
        ports:
        - containerPort: 8080
        env:
        - name: PORT
          value: "8080"
        - name: OPENAI_API_KEY
          valueFrom:
            secretKeyRef:
              name: ai-secrets
              key: openai-api-key
        - name: HMAC_SECRET_KEY
          valueFrom:
            secretKeyRef:
              name: ai-secrets
              key: hmac-secret
        - name: JWT_SECRET_KEY
          valueFrom:
            secretKeyRef:
              name: ai-secrets
              key: jwt-secret
        - name: REDIS_URL
          value: "redis://redis-service:6379"
        resources:
          requests:
            memory: "64Mi"
            cpu: "50m"
          limits:
            memory: "128Mi"
            cpu: "100m"
        livenessProbe:
          httpGet:
            path: /live
            port: 8080
          initialDelaySeconds: 30
          periodSeconds: 10
        readinessProbe:
          httpGet:
            path: /ready
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 5
---
apiVersion: v1
kind: Service
metadata:
  name: go-ai-gateway-service
spec:
  selector:
    app: go-ai-gateway
  ports:
  - protocol: TCP
    port: 80
    targetPort: 8080
  type: LoadBalancer
---
apiVersion: v1
kind: Secret
metadata:
  name: ai-secrets
type: Opaque
data:
  openai-api-key: <base64-encoded-key>
  hmac-secret: <base64-encoded-secret>
  jwt-secret: <base64-encoded-secret>
```

### Redis Configuration

Create `k8s/redis.yaml`:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: redis
spec:
  replicas: 1
  selector:
    matchLabels:
      app: redis
  template:
    metadata:
      labels:
        app: redis
    spec:
      containers:
      - name: redis
        image: redis:7-alpine
        ports:
        - containerPort: 6379
        resources:
          requests:
            memory: "64Mi"
            cpu: "50m"
          limits:
            memory: "128Mi"
            cpu: "100m"
---
apiVersion: v1
kind: Service
metadata:
  name: redis-service
spec:
  selector:
    app: redis
  ports:
  - protocol: TCP
    port: 6379
    targetPort: 6379
```

### Deployment Commands

```bash
# Create secrets
kubectl create secret generic ai-secrets \
  --from-literal=openai-api-key=your-key \
  --from-literal=hmac-secret=$(openssl rand -hex 32) \
  --from-literal=jwt-secret=$(openssl rand -hex 32)

# Deploy Redis
kubectl apply -f k8s/redis.yaml

# Deploy Gateway
kubectl apply -f k8s/deployment.yaml

# Check status
kubectl get pods
kubectl get services

# View logs
kubectl logs -f deployment/go-ai-gateway

# Scale deployment
kubectl scale deployment go-ai-gateway --replicas=5
```

## Monitoring and Observability

### Prometheus Configuration

Create `monitoring/prometheus.yml`:

```yaml
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'go-ai-gateway'
    static_configs:
      - targets: ['gateway:8080']
    metrics_path: /metrics
    scrape_interval: 10s
```

### Grafana Dashboard

See `monitoring/grafana-dashboard.json` for a complete dashboard configuration with:

- Request rate and latency metrics
- Error rate monitoring
- Token usage and cost tracking
- Provider health status
- Cache hit rates
- Active streams and queue depth

## Security Considerations

### Environment Variables

Never commit secrets to version control. Use:

- Platform-specific secret management
- Environment variable injection
- Secret management services (AWS Secrets Manager, etc.)

### Network Security

- Use HTTPS in production
- Configure proper CORS origins
- Implement rate limiting
- Use private networks where possible

### Container Security

- Use non-root users in containers
- Scan images for vulnerabilities
- Keep base images updated
- Use minimal base images (Alpine, distroless)

## Performance Tuning

### Resource Allocation

- **CPU**: Start with 100m, scale based on load
- **Memory**: Start with 128Mi, monitor usage
- **Replicas**: Scale horizontally for high availability

### Caching

- Use Redis for distributed caching
- Configure appropriate TTL values
- Monitor cache hit rates

### Load Balancing

- Use platform load balancers
- Configure health checks
- Implement graceful shutdown

This deployment guide provides production-ready configurations for major platforms. Choose the platform that best fits your infrastructure and scaling requirements.