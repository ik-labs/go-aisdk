#!/bin/bash

# Go AI SDK - Interactive Hackathon Demo
# This script provides an interactive menu for exploring specific features

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
PURPLE='\033[0;35m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

DEMO_PORT=8080
GATEWAY_PID=""

# Function to print colored headers
print_header() {
    echo -e "\n${BLUE}========================================${NC}"
    echo -e "${BLUE}$1${NC}"
    echo -e "${BLUE}========================================${NC}\n"
}

print_step() {
    echo -e "${GREEN}➤ $1${NC}"
}

print_info() {
    echo -e "${CYAN}ℹ $1${NC}"
}

print_warning() {
    echo -e "${YELLOW}⚠ $1${NC}"
}

print_error() {
    echo -e "${RED}✗ $1${NC}"
}

# Cleanup function
cleanup() {
    if [ ! -z "$GATEWAY_PID" ]; then
        print_info "Stopping gateway service..."
        kill $GATEWAY_PID 2>/dev/null || true
        wait $GATEWAY_PID 2>/dev/null || true
    fi
}

trap cleanup EXIT

# Start gateway if not running
ensure_gateway_running() {
    if [ -z "$GATEWAY_PID" ] || ! kill -0 $GATEWAY_PID 2>/dev/null; then
        print_step "Starting gateway service..."
        
        # Create demo config
        cat > /tmp/demo-config.env << EOF
PORT=$DEMO_PORT
LOG_LEVEL=info
GATEWAY_HMAC_KEY=demo-hmac-key-for-hackathon
JWT_SECRET=demo-jwt-secret-for-browsers
OPENAI_API_KEY=${OPENAI_API_KEY:-demo-key}
ANTHROPIC_API_KEY=${ANTHROPIC_API_KEY:-demo-key}
EOF
        
        # Build if needed
        if [ ! -f "./bin/gateway" ]; then
            print_step "Building gateway..."
            make gateway-local
        fi
        
        # Start gateway
        env $(cat /tmp/demo-config.env | xargs) ./bin/gateway &
        GATEWAY_PID=$!
        
        # Wait for ready
        for i in {1..10}; do
            if curl -s http://localhost:$DEMO_PORT/ready > /dev/null 2>&1; then
                print_info "Gateway ready at http://localhost:$DEMO_PORT"
                break
            fi
            sleep 1
        done
    fi
}

# Interactive streaming demo
demo_interactive_streaming() {
    print_header "INTERACTIVE STREAMING DEMO"
    ensure_gateway_running
    
    echo -e "${CYAN}Enter your message (or 'quit' to return to menu):${NC}"
    read -p "> " user_message
    
    if [ "$user_message" = "quit" ]; then
        return
    fi
    
    # Create streaming request
    cat > /tmp/interactive-stream.json << EOF
{
    "messages": [
        {
            "role": "user",
            "content": [{"type": "text", "data": "$user_message"}]
        }
    ],
    "model": "openai:gpt-4o-mini",
    "stream": true,
    "max_tokens": 200
}
EOF
    
    print_step "Streaming response:"
    curl -s -X POST \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer demo-token" \
        -d @/tmp/interactive-stream.json \
        http://localhost:$DEMO_PORT/v1/stream | \
    while IFS= read -r line; do
        if [[ $line == data:* ]]; then
            echo "$line" | sed 's/^data: //' | jq -r '.delta // empty' 2>/dev/null | tr -d '\n'
        fi
    done
    echo -e "\n"
}

# Interactive tool calling demo
demo_interactive_tools() {
    print_header "INTERACTIVE TOOL CALLING DEMO"
    ensure_gateway_running
    
    echo -e "${CYAN}Ask a question that might need tools (weather, calculations, etc.):${NC}"
    read -p "> " user_question
    
    if [ "$user_question" = "quit" ]; then
        return
    fi
    
    # Create tool request
    cat > /tmp/interactive-tools.json << EOF
{
    "messages": [
        {
            "role": "user",
            "content": [{"type": "text", "data": "$user_question"}]
        }
    ],
    "model": "openai:gpt-4o-mini",
    "tools": [
        {
            "name": "get_weather",
            "description": "Get current weather for a location",
            "parameters": {
                "type": "object",
                "properties": {
                    "location": {"type": "string", "description": "City name"},
                    "units": {"type": "string", "enum": ["celsius", "fahrenheit"]}
                },
                "required": ["location"]
            }
        },
        {
            "name": "calculate",
            "description": "Perform mathematical calculations",
            "parameters": {
                "type": "object",
                "properties": {
                    "expression": {"type": "string", "description": "Mathematical expression"}
                },
                "required": ["expression"]
            }
        }
    ],
    "stream": true
}
EOF
    
    print_step "Processing with tools..."
    curl -s -X POST \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer demo-token" \
        -d @/tmp/interactive-tools.json \
        http://localhost:$DEMO_PORT/v1/stream | head -20
}

# Show live metrics
demo_live_metrics() {
    print_header "LIVE METRICS DASHBOARD"
    ensure_gateway_running
    
    print_step "Current Prometheus metrics:"
    curl -s http://localhost:$DEMO_PORT/metrics | grep -E "llm_|gateway_" | head -20
    
    echo -e "\n${CYAN}Press Enter to refresh metrics, or 'q' to quit:${NC}"
    while true; do
        read -p "> " input
        if [ "$input" = "q" ]; then
            break
        fi
        clear
        print_header "LIVE METRICS DASHBOARD (Updated)"
        curl -s http://localhost:$DEMO_PORT/metrics | grep -E "llm_|gateway_" | head -20
        echo -e "\n${CYAN}Press Enter to refresh, or 'q' to quit:${NC}"
    done
}

# Test different providers
demo_provider_comparison() {
    print_header "PROVIDER COMPARISON DEMO"
    ensure_gateway_running
    
    local test_prompt="Explain quantum computing in one sentence."
    
    print_step "Testing same prompt across different providers..."
    
    for provider in "openai:gpt-4o-mini" "anthropic:claude-3-haiku-20240307"; do
        echo -e "\n${YELLOW}Testing $provider:${NC}"
        
        cat > /tmp/provider-test.json << EOF
{
    "messages": [
        {
            "role": "user",
            "content": [{"type": "text", "data": "$test_prompt"}]
        }
    ],
    "model": "$provider",
    "max_tokens": 100
}
EOF
        
        curl -s -X POST \
            -H "Content-Type: application/json" \
            -H "Authorization: Bearer demo-token" \
            -d @/tmp/provider-test.json \
            http://localhost:$DEMO_PORT/v1/chat | jq -r '.messages[0].content[0].data' 2>/dev/null || echo "Provider not available"
    done
}

# Performance testing
demo_performance_test() {
    print_header "PERFORMANCE TESTING"
    ensure_gateway_running
    
    print_step "Running concurrent request test..."
    
    # Create test request
    cat > /tmp/perf-test.json << 'EOF'
{
    "messages": [
        {
            "role": "user",
            "content": [{"type": "text", "data": "Count to 3 quickly."}]
        }
    ],
    "model": "openai:gpt-4o-mini",
    "max_tokens": 50
}
EOF
    
    print_info "Sending 10 concurrent requests..."
    start_time=$(date +%s.%N)
    
    for i in {1..10}; do
        curl -s -X POST \
            -H "Content-Type: application/json" \
            -H "Authorization: Bearer demo-token" \
            -d @/tmp/perf-test.json \
            http://localhost:$DEMO_PORT/v1/chat > /tmp/perf-result-$i.json &
    done
    wait
    
    end_time=$(date +%s.%N)
    duration=$(echo "$end_time - $start_time" | bc -l)
    
    print_info "Completed 10 requests in ${duration}s"
    print_info "Average: $(echo "scale=3; $duration / 10" | bc -l)s per request"
    
    # Show metrics
    echo -e "\n${CYAN}Updated metrics:${NC}"
    curl -s http://localhost:$DEMO_PORT/metrics | grep -E "llm_requests_total|llm_latency"
}

# Configuration explorer
demo_config_explorer() {
    print_header "CONFIGURATION EXPLORER"
    
    echo -e "${CYAN}Choose configuration to explore:${NC}"
    echo "1. Default routing policies"
    echo "2. CORS configuration examples"
    echo "3. Pricing tables"
    echo "4. Environment variables"
    echo "5. Return to main menu"
    
    read -p "Select option (1-5): " choice
    
    case $choice in
        1)
            print_step "Default routing policies:"
            cat configs/defaults.yaml
            ;;
        2)
            print_step "CORS configuration examples:"
            cat configs/cors-examples.yaml
            ;;
        3)
            print_step "Pricing tables:"
            cat configs/pricing.json | jq . | head -30
            ;;
        4)
            print_step "Environment variables template:"
            cat .env.example
            ;;
        5)
            return
            ;;
        *)
            print_error "Invalid option"
            ;;
    esac
    
    echo -e "\n${CYAN}Press Enter to continue...${NC}"
    read
}

# Documentation browser
demo_documentation() {
    print_header "DOCUMENTATION BROWSER"
    
    echo -e "${CYAN}Choose documentation to view:${NC}"
    echo "1. API Documentation"
    echo "2. Compatibility Guide"
    echo "3. Migration Examples"
    echo "4. Feature Status"
    echo "5. Deployment Guide"
    echo "6. Return to main menu"
    
    read -p "Select option (1-6): " choice
    
    case $choice in
        1)
            print_step "API Documentation:"
            echo "Available endpoints:"
            echo "POST /v1/chat - Non-streaming chat completion"
            echo "POST /v1/stream - Streaming chat with SSE"
            echo "GET /live - Liveness probe"
            echo "GET /ready - Readiness probe"
            echo "GET /metrics - Prometheus metrics"
            ;;
        2)
            if [ -f "docs/COMPATIBILITY.md" ]; then
                print_step "Compatibility Guide:"
                head -50 docs/COMPATIBILITY.md
            else
                print_warning "Compatibility guide not found"
            fi
            ;;
        3)
            if [ -f "docs/MIGRATION_EXAMPLES.md" ]; then
                print_step "Migration Examples:"
                head -50 docs/MIGRATION_EXAMPLES.md
            else
                print_warning "Migration examples not found"
            fi
            ;;
        4)
            if [ -f "docs/FEATURE_STATUS.md" ]; then
                print_step "Feature Status:"
                head -50 docs/FEATURE_STATUS.md
            else
                print_warning "Feature status not found"
            fi
            ;;
        5)
            if [ -f "docs/DEPLOYMENT.md" ]; then
                print_step "Deployment Guide:"
                head -50 docs/DEPLOYMENT.md
            else
                print_warning "Deployment guide not found"
            fi
            ;;
        6)
            return
            ;;
        *)
            print_error "Invalid option"
            ;;
    esac
    
    echo -e "\n${CYAN}Press Enter to continue...${NC}"
    read
}

# Main menu
show_menu() {
    clear
    print_header "GO AI SDK - INTERACTIVE DEMO"
    
    echo -e "${CYAN}Choose a demo to run:${NC}"
    echo
    echo "  ${GREEN}Core Features:${NC}"
    echo "    1. Interactive Streaming Chat"
    echo "    2. Tool Calling Demo"
    echo "    3. Provider Comparison"
    echo "    4. Performance Testing"
    echo
    echo "  ${YELLOW}Monitoring & Config:${NC}"
    echo "    5. Live Metrics Dashboard"
    echo "    6. Configuration Explorer"
    echo "    7. Documentation Browser"
    echo
    echo "  ${PURPLE}Utilities:${NC}"
    echo "    8. Run Full Demo Script"
    echo "    9. Gateway Status"
    echo "    0. Exit"
    echo
    
    if [ ! -z "$GATEWAY_PID" ] && kill -0 $GATEWAY_PID 2>/dev/null; then
        echo -e "  ${GREEN}Gateway Status: Running (PID: $GATEWAY_PID)${NC}"
    else
        echo -e "  ${RED}Gateway Status: Stopped${NC}"
    fi
    echo
}

# Main loop
main() {
    while true; do
        show_menu
        read -p "Select option (0-9): " choice
        
        case $choice in
            1)
                demo_interactive_streaming
                ;;
            2)
                demo_interactive_tools
                ;;
            3)
                demo_provider_comparison
                ;;
            4)
                demo_performance_test
                ;;
            5)
                demo_live_metrics
                ;;
            6)
                demo_config_explorer
                ;;
            7)
                demo_documentation
                ;;
            8)
                print_info "Running full demo script..."
                ./demo-script.sh
                ;;
            9)
                if [ ! -z "$GATEWAY_PID" ] && kill -0 $GATEWAY_PID 2>/dev/null; then
                    print_info "Gateway is running on port $DEMO_PORT"
                    print_info "Health check: $(curl -s http://localhost:$DEMO_PORT/live | jq -r .status 2>/dev/null || echo 'Not responding')"
                else
                    print_warning "Gateway is not running"
                fi
                echo -e "\n${CYAN}Press Enter to continue...${NC}"
                read
                ;;
            0)
                print_info "Goodbye!"
                exit 0
                ;;
            *)
                print_error "Invalid option. Please try again."
                sleep 1
                ;;
        esac
    done
}

# Check prerequisites
if [ ! -f "go.mod" ]; then
    print_error "Not in Go AI SDK project directory. Please run from project root."
    exit 1
fi

# Run main loop
main