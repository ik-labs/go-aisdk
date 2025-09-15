#!/bin/bash

# Go AI SDK Demo Requirements Checker
# Run this script first to ensure your system is ready for the demo

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

print_header() {
    echo -e "\n${BLUE}========================================${NC}"
    echo -e "${BLUE}$1${NC}"
    echo -e "${BLUE}========================================${NC}\n"
}

print_check() {
    echo -e "${CYAN}Checking $1...${NC}"
}

print_success() {
    echo -e "${GREEN}✅ $1${NC}"
}

print_warning() {
    echo -e "${YELLOW}⚠️  $1${NC}"
}

print_error() {
    echo -e "${RED}❌ $1${NC}"
}

print_info() {
    echo -e "${CYAN}ℹ️  $1${NC}"
}

# Main requirements check
main() {
    print_header "GO AI SDK DEMO - REQUIREMENTS CHECK"
    
    local all_good=true
    
    # Check Go installation
    print_check "Go installation"
    if command -v go &> /dev/null; then
        GO_VERSION=$(go version)
        print_success "$GO_VERSION"
        
        # Check Go version
        GO_VERSION_NUM=$(go version | grep -oE 'go[0-9]+\.[0-9]+' | sed 's/go//')
        MAJOR=$(echo $GO_VERSION_NUM | cut -d. -f1)
        MINOR=$(echo $GO_VERSION_NUM | cut -d. -f2)
        
        if [ "$MAJOR" -gt 1 ] || ([ "$MAJOR" -eq 1 ] && [ "$MINOR" -ge 21 ]); then
            print_success "Go version is compatible (1.21+ required)"
        else
            print_warning "Go version may be too old (1.21+ recommended)"
        fi
    else
        print_error "Go is not installed"
        print_info "Install from: https://golang.org/doc/install"
        all_good=false
    fi
    
    # Check curl
    print_check "curl"
    if command -v curl &> /dev/null; then
        print_success "curl is available"
    else
        print_error "curl is required but not installed"
        all_good=false
    fi
    
    # Check jq (optional but recommended)
    print_check "jq (optional)"
    if command -v jq &> /dev/null; then
        print_success "jq is available for JSON formatting"
    else
        print_warning "jq not found - install for better JSON output"
        print_info "macOS: brew install jq"
        print_info "Ubuntu/Debian: sudo apt-get install jq"
        print_info "CentOS/RHEL: sudo yum install jq"
    fi
    
    # Check project structure
    print_check "project structure"
    if [ -f "go.mod" ]; then
        print_success "Go module found"
    else
        print_error "go.mod not found - please run from Go AI SDK project root"
        all_good=false
    fi
    
    if [ -f "cmd/gateway/main.go" ]; then
        print_success "Gateway source code found"
    else
        print_error "Gateway source code not found"
        all_good=false
    fi
    
    if [ -f "generate-demo-jwt.go" ]; then
        print_success "JWT generator source found"
    else
        print_error "JWT generator source not found"
        all_good=false
    fi
    
    if [ -f "generate-hmac-auth.go" ]; then
        print_success "HMAC generator source found"
    else
        print_error "HMAC generator source not found"
        all_good=false
    fi
    
    if [ -f "demo-script.sh" ]; then
        print_success "Demo script found"
        if [ -x "demo-script.sh" ]; then
            print_success "Demo script is executable"
        else
            print_warning "Demo script is not executable - fixing..."
            chmod +x demo-script.sh
            print_success "Demo script made executable"
        fi
    else
        print_error "Demo script not found"
        all_good=false
    fi
    
    # Check network connectivity
    print_check "network connectivity"
    if curl -s --connect-timeout 5 http://httpbin.org/status/200 > /dev/null 2>&1; then
        print_success "Network connectivity confirmed"
    else
        print_warning "Network connectivity issues - demo will still work locally"
    fi
    
    # Check port availability
    print_check "port 8080 availability"
    if lsof -i :8080 > /dev/null 2>&1; then
        print_warning "Port 8080 is in use - demo may fail to start"
        print_info "Stop any services using port 8080 or the demo will use a different port"
    else
        print_success "Port 8080 is available"
    fi
    
    # Check API keys (optional)
    print_check "API keys (optional)"
    if [ ! -z "$OPENAI_API_KEY" ] || [ ! -z "$ANTHROPIC_API_KEY" ]; then
        print_success "API keys found - full demo experience available"
    else
        print_warning "No API keys found"
        print_info "Demo will work but show policy violations (which still demonstrates the system!)"
        print_info "For full API integration:"
        print_info "  export OPENAI_API_KEY='your-openai-key'"
        print_info "  export ANTHROPIC_API_KEY='your-anthropic-key'"
    fi
    
    # Final summary
    echo
    print_header "REQUIREMENTS CHECK SUMMARY"
    
    if [ "$all_good" = true ]; then
        print_success "All requirements met! Ready to run the demo."
        echo
        print_info "To start the demo, run:"
        echo -e "  ${YELLOW}./demo-script.sh${NC}"
        echo
        print_info "For a simpler architecture-focused demo, run:"
        echo -e "  ${YELLOW}./simple-demo.sh${NC}"
    else
        print_error "Some requirements are missing. Please fix the issues above."
        echo
        print_info "After fixing the issues, run this script again to verify."
    fi
    
    echo
}

main "$@"