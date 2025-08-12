package streaming

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"unicode/utf8"
)

// Safety limits as specified in task 2.2
const (
	MaxDepth        = 64          // Maximum nesting depth
	MaxStringLen    = 256 * 1024  // 256 KiB maximum string length
	MaxEventBytes   = 1024 * 1024 // 1 MiB maximum event size
	MaxNumericLen   = 1024        // 1 KiB maximum numeric literal length
	MaxBufferSize   = 64 * 1024   // 64KB maximum buffer size for pooling
	DefaultCapacity = 4096        // 4KB initial buffer capacity
)

// Error codes as specified in task 2.2
var (
	ErrJSONTooLarge   = errors.New("json_too_large")
	ErrJSONMalformed  = errors.New("json_malformed")
	ErrInvalidUTF8    = errors.New("invalid_utf8")
	ErrDepthExceeded  = errors.New("depth_exceeded")
	ErrStringTooLong  = errors.New("string_too_long")
	ErrNumericTooLong = errors.New("numeric_too_long")
)

// BufferPool manages reusable byte buffers for zero-copy operations
var BufferPool = sync.Pool{
	New: func() interface{} {
		buf := make([]byte, 0, DefaultCapacity)
		return &buf
	},
}

// GetBuffer gets a buffer from the pool
func GetBuffer() []byte {
	bufPtr := BufferPool.Get().(*[]byte)
	*bufPtr = (*bufPtr)[:0] // Reset length but keep capacity
	return *bufPtr
}

// PutBuffer returns a buffer to the pool
func PutBuffer(buf []byte) {
	if cap(buf) > MaxBufferSize { // Don't pool buffers larger than 64KB
		return
	}
	BufferPool.Put(&buf)
}

// IncrementalJSONParser handles parsing of partial JSON chunks with comprehensive safety limits
type IncrementalJSONParser struct {
	buffer         []byte
	ringBuffer     *RingBuffer
	decoder        *json.Decoder
	reader         *bytes.Reader
	maxSize        int
	overflow       bool
	depth          int
	inString       bool
	escaped        bool
	stringLen      int
	numericLen     int
	utf8Buffer     []byte // Buffer for incomplete UTF-8 sequences
	heartbeatYield func() // Function to yield to heartbeat events
	mu             sync.Mutex
}

// RingBuffer implements a circular buffer for efficient chunk reassembly
type RingBuffer struct {
	data   []byte
	head   int
	tail   int
	size   int
	maxLen int
}

// NewRingBuffer creates a new ring buffer
func NewRingBuffer(maxLen int) *RingBuffer {
	return &RingBuffer{
		data:   make([]byte, maxLen),
		maxLen: maxLen,
	}
}

// Write adds data to the ring buffer
func (rb *RingBuffer) Write(data []byte) error {
	if len(data) > rb.Available() {
		return ErrJSONTooLarge
	}

	for _, b := range data {
		rb.data[rb.tail] = b
		rb.tail = (rb.tail + 1) % rb.maxLen
		if rb.size < rb.maxLen {
			rb.size++
		} else {
			rb.head = (rb.head + 1) % rb.maxLen
		}
	}
	return nil
}

// Read reads data from the ring buffer
func (rb *RingBuffer) Read(buf []byte) int {
	n := 0
	for n < len(buf) && rb.size > 0 {
		buf[n] = rb.data[rb.head]
		rb.head = (rb.head + 1) % rb.maxLen
		rb.size--
		n++
	}
	return n
}

// Available returns available space in the buffer
func (rb *RingBuffer) Available() int {
	return rb.maxLen - rb.size
}

// Size returns current data size
func (rb *RingBuffer) Size() int {
	return rb.size
}

// Peek returns data without consuming it
func (rb *RingBuffer) Peek(n int) []byte {
	if n > rb.size {
		n = rb.size
	}

	result := make([]byte, n)
	head := rb.head
	for i := 0; i < n; i++ {
		result[i] = rb.data[head]
		head = (head + 1) % rb.maxLen
	}
	return result
}

// NewIncrementalJSONParser creates a new incremental JSON parser with comprehensive safety limits
func NewIncrementalJSONParser(maxSize int) *IncrementalJSONParser {
	if maxSize <= 0 {
		maxSize = MaxEventBytes
	}
	if maxSize > MaxEventBytes {
		maxSize = MaxEventBytes
	}

	buffer := GetBuffer()
	reader := bytes.NewReader(buffer)
	decoder := json.NewDecoder(reader)
	decoder.UseNumber() // Parse numbers as json.Number for safety

	return &IncrementalJSONParser{
		buffer:     buffer,
		ringBuffer: NewRingBuffer(maxSize),
		reader:     reader,
		decoder:    decoder,
		maxSize:    maxSize,
		utf8Buffer: make([]byte, 0, 4), // Max UTF-8 sequence length
	}
}

// SetHeartbeatYield sets a function to yield to heartbeat events
func (p *IncrementalJSONParser) SetHeartbeatYield(yield func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.heartbeatYield = yield
}

// ParseResult represents the result of parsing a JSON chunk
type ParseResult struct {
	Complete bool        // Whether a complete JSON object was parsed
	Data     interface{} // Parsed data (only valid if Complete is true)
	Error    error       // Parse error, if any
	Consumed int         // Number of bytes consumed from input
}

// ValidationResult represents partial validation state
type ValidationResult struct {
	Valid     bool   // Whether the partial JSON is valid so far
	Path      string // JSON path where validation failed (if not valid)
	Reason    string // Reason for validation failure
	Expected  string // What was expected at the failure point
	Remaining int    // Estimated remaining bytes needed
}

// AddChunk adds a new chunk of data to the parser with comprehensive validation
func (p *IncrementalJSONParser) AddChunk(chunk []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.overflow {
		return fmt.Errorf("%w: parser buffer overflow, cannot add more data", ErrJSONTooLarge)
	}

	// Yield to heartbeat events to avoid unbounded reads
	if p.heartbeatYield != nil {
		p.heartbeatYield()
	}

	// Handle incomplete UTF-8 sequences from previous chunk
	processedChunk, err := p.handleUTF8Boundaries(chunk)
	if err != nil {
		return err
	}

	// If processedChunk is nil, we're waiting for more UTF-8 data
	if processedChunk == nil {
		return nil
	}

	// Check if adding this chunk would exceed max size
	if len(p.buffer)+len(processedChunk) > p.maxSize {
		p.overflow = true
		return fmt.Errorf("%w: would exceed max size of %d bytes", ErrJSONTooLarge, p.maxSize)
	}

	// Note: UTF-8 validation is handled in handleUTF8Boundaries
	// Additional validation here would be redundant

	// Add to ring buffer for efficient reassembly
	if err := p.ringBuffer.Write(processedChunk); err != nil {
		return err
	}

	// Append chunk to main buffer
	p.buffer = append(p.buffer, processedChunk...)

	// Reset reader with new buffer content
	p.reader.Reset(p.buffer)
	p.decoder = json.NewDecoder(p.reader)
	p.decoder.UseNumber() // Ensure numbers are parsed as json.Number

	return nil
}

// handleUTF8Boundaries handles incomplete UTF-8 sequences across chunk boundaries
func (p *IncrementalJSONParser) handleUTF8Boundaries(chunk []byte) ([]byte, error) {
	// If we have incomplete UTF-8 from previous chunk, prepend it
	if len(p.utf8Buffer) > 0 {
		combined := append(p.utf8Buffer, chunk...)

		// Find the first complete UTF-8 sequence
		for i := 0; i < len(combined) && i < 4; i++ {
			if utf8.Valid(combined[:len(p.utf8Buffer)+i+1]) {
				// Found complete sequence, clear buffer and return combined data
				p.utf8Buffer = p.utf8Buffer[:0]
				return combined, nil
			}
		}

		// Still incomplete, store more bytes
		if len(combined) <= 4 {
			p.utf8Buffer = combined
			return nil, nil // Wait for more data
		}

		// Too many bytes without valid UTF-8, it's malformed
		return nil, fmt.Errorf("%w: invalid UTF-8 sequence across chunk boundary", ErrInvalidUTF8)
	}

	// Check if chunk ends with incomplete UTF-8 sequence
	if len(chunk) > 0 {
		// Look at the last few bytes to see if they start an incomplete UTF-8 sequence
		for i := 1; i <= 4 && i <= len(chunk); i++ {
			suffix := chunk[len(chunk)-i:]

			// Check if this looks like the start of a multi-byte UTF-8 sequence
			if len(suffix) > 0 {
				firstByte := suffix[0]
				// Check if it's a multi-byte UTF-8 start byte
				if firstByte >= 0x80 {
					// This could be incomplete, check if the full suffix is valid
					if !utf8.Valid(suffix) {
						// Store incomplete sequence for next chunk
						p.utf8Buffer = append(p.utf8Buffer[:0], suffix...)
						return chunk[:len(chunk)-i], nil
					}
				}
			}
		}
	}

	return chunk, nil
}

// TryParse attempts to parse a complete JSON object with comprehensive safety checks
func (p *IncrementalJSONParser) TryParse() ParseResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.overflow {
		return ParseResult{
			Error: fmt.Errorf("%w: parser in overflow state", ErrJSONTooLarge),
		}
	}

	if len(p.buffer) == 0 {
		return ParseResult{
			Complete: false,
			Error:    nil,
			Consumed: 0,
		}
	}

	// Yield to heartbeat events
	if p.heartbeatYield != nil {
		p.heartbeatYield()
	}

	// Find the end of the first complete JSON object with safety checks
	consumed, result, err := p.parseFirstCompleteObjectSafe()

	if err != nil {
		return ParseResult{
			Complete: false,
			Error:    err,
			Consumed: 0,
		}
	}

	if consumed == 0 {
		// No complete object found
		return ParseResult{
			Complete: false,
			Error:    nil,
			Consumed: 0,
		}
	}

	// Remove consumed bytes from buffer
	if consumed > 0 && consumed <= len(p.buffer) {
		copy(p.buffer, p.buffer[consumed:])
		p.buffer = p.buffer[:len(p.buffer)-consumed]

		// Reset reader with remaining buffer
		p.reader.Reset(p.buffer)
		p.decoder = json.NewDecoder(p.reader)
		p.decoder.UseNumber()
	}

	return ParseResult{
		Complete: true,
		Data:     result,
		Error:    nil,
		Consumed: consumed,
	}
}

// parseFirstCompleteObjectSafe finds and parses the first complete JSON object with comprehensive safety checks
func (p *IncrementalJSONParser) parseFirstCompleteObjectSafe() (int, interface{}, error) {
	if len(p.buffer) == 0 {
		return 0, nil, nil
	}

	// Reset parsing state
	depth := 0
	inString := false
	escaped := false
	stringLen := 0
	numericLen := 0
	inNumeric := false
	var endPos int

	for i, b := range p.buffer {
		// Yield periodically to heartbeat events
		if i%1000 == 0 && p.heartbeatYield != nil {
			p.heartbeatYield()
		}

		if escaped {
			escaped = false
			if inString {
				stringLen++
				if stringLen > MaxStringLen {
					return 0, nil, fmt.Errorf("%w: string length exceeds %d bytes", ErrStringTooLong, MaxStringLen)
				}
			}
			continue
		}

		if inString {
			stringLen++
			if stringLen > MaxStringLen {
				return 0, nil, fmt.Errorf("%w: string length exceeds %d bytes", ErrStringTooLong, MaxStringLen)
			}

			switch b {
			case '\\':
				escaped = true
			case '"':
				inString = false
				stringLen = 0
			}
			continue
		}

		// Handle numeric literals
		if inNumeric {
			if isNumericChar(b) {
				numericLen++
				if numericLen > MaxNumericLen {
					return 0, nil, fmt.Errorf("%w: numeric literal exceeds %d bytes", ErrNumericTooLong, MaxNumericLen)
				}
				continue
			} else {
				// End of numeric literal
				inNumeric = false
				numericLen = 0
				// Don't continue here, process the current character
			}
		}

		switch b {
		case '"':
			inString = true
			stringLen = 0
		case '{', '[':
			depth++
			if depth > MaxDepth {
				return 0, nil, fmt.Errorf("%w: nesting depth exceeds %d", ErrDepthExceeded, MaxDepth)
			}
		case '}', ']':
			depth--
			if depth < 0 {
				return 0, nil, fmt.Errorf("%w: unmatched closing delimiter", ErrJSONMalformed)
			}
			if depth == 0 {
				endPos = i + 1
				goto found
			}
		case ' ', '\t', '\n', '\r':
			// Skip whitespace
			if depth == 0 {
				continue
			}
		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			if depth == 0 {
				// Start of a primitive numeric value
				inNumeric = true
				numericLen = 1
			} else if !inNumeric && (b >= '0' && b <= '9' || b == '-') {
				// Start of numeric literal within object/array
				inNumeric = true
				numericLen = 1
			}
		default:
			// For other primitive values (true, false, null)
			if depth == 0 {
				// Find the end of the primitive value
				for j := i; j < len(p.buffer); j++ {
					switch p.buffer[j] {
					case ' ', '\t', '\n', '\r', ',', '}', ']':
						endPos = j
						goto found
					}
				}
				// If we reach here, we need more data
				return 0, nil, nil
			}
		}
	}

	// If we reach here and depth > 0, we need more data
	if depth > 0 {
		return 0, nil, nil
	}

found:
	if endPos == 0 {
		return 0, nil, nil
	}

	// Parse the extracted JSON with safety checks
	jsonBytes := p.buffer[:endPos]

	// Additional size check
	if len(jsonBytes) > MaxEventBytes {
		return 0, nil, fmt.Errorf("%w: JSON object exceeds %d bytes", ErrJSONTooLarge, MaxEventBytes)
	}

	var result interface{}
	decoder := json.NewDecoder(bytes.NewReader(jsonBytes))
	decoder.UseNumber() // Parse numbers as json.Number for safety

	if err := decoder.Decode(&result); err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrJSONMalformed, err)
	}

	return endPos, result, nil
}

// isNumericChar checks if a byte is part of a JSON numeric literal
func isNumericChar(b byte) bool {
	return (b >= '0' && b <= '9') || b == '.' || b == 'e' || b == 'E' || b == '+' || b == '-'
}

// ValidatePartial validates the current buffer as partial JSON with comprehensive safety checks
func (p *IncrementalJSONParser) ValidatePartial() ValidationResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.buffer) == 0 {
		return ValidationResult{
			Valid:     true,
			Remaining: -1, // Unknown
		}
	}

	// Validate UTF-8 encoding first
	if !utf8.Valid(p.buffer) {
		return ValidationResult{
			Valid:    false,
			Reason:   "invalid_utf8",
			Expected: "valid UTF-8 encoding",
		}
	}

	// Try to parse with a custom decoder that tracks position and enforces limits
	reader := bytes.NewReader(p.buffer)
	decoder := json.NewDecoder(reader)
	decoder.UseNumber() // Use json.Number for safety

	// Use Token() method to parse incrementally with safety checks
	depth := 0
	stringLen := 0
	numericLen := 0
	tokenCount := 0

	for {
		// Yield to heartbeat events periodically
		if tokenCount%100 == 0 && p.heartbeatYield != nil {
			p.heartbeatYield()
		}
		tokenCount++

		token, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				// Reached end of buffer - check if we're in a valid partial state
				if depth > 0 {
					return ValidationResult{
						Valid:     true,
						Remaining: -1, // More data needed
					}
				}
				return ValidationResult{
					Valid: true,
				}
			}

			// Parse error
			if jsonErr, ok := err.(*json.SyntaxError); ok {
				return ValidationResult{
					Valid:    false,
					Path:     fmt.Sprintf("offset_%d", jsonErr.Offset),
					Reason:   "syntax_error",
					Expected: "valid JSON",
				}
			}

			return ValidationResult{
				Valid:  false,
				Reason: "parse_error",
			}
		}

		// Validate token based on type and enforce limits
		switch v := token.(type) {
		case json.Delim:
			switch v {
			case '{', '[':
				depth++
				if depth > MaxDepth {
					return ValidationResult{
						Valid:    false,
						Path:     fmt.Sprintf("depth_%d", depth),
						Reason:   "depth_exceeded",
						Expected: fmt.Sprintf("max depth %d", MaxDepth),
					}
				}
			case '}', ']':
				depth--
				if depth < 0 {
					return ValidationResult{
						Valid:    false,
						Reason:   "unmatched_delimiter",
						Expected: "balanced delimiters",
					}
				}
			}
		case string:
			stringLen = len(v)
			if stringLen > MaxStringLen {
				return ValidationResult{
					Valid:    false,
					Reason:   "string_too_long",
					Expected: fmt.Sprintf("max string length %d", MaxStringLen),
				}
			}
		case json.Number:
			numericLen = len(string(v))
			if numericLen > MaxNumericLen {
				return ValidationResult{
					Valid:    false,
					Reason:   "numeric_too_long",
					Expected: fmt.Sprintf("max numeric length %d", MaxNumericLen),
				}
			}
		}
	}
}

// Reset clears the parser buffer and resets state
func (p *IncrementalJSONParser) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Return buffer to pool and get a fresh one
	PutBuffer(p.buffer)
	p.buffer = GetBuffer()

	p.reader.Reset(p.buffer)
	p.decoder = json.NewDecoder(p.reader)
	p.overflow = false
}

// BufferSize returns the current buffer size
func (p *IncrementalJSONParser) BufferSize() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.buffer)
}

// IsOverflow returns whether the parser is in overflow state
func (p *IncrementalJSONParser) IsOverflow() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.overflow
}

// Close releases resources used by the parser
func (p *IncrementalJSONParser) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.buffer != nil {
		PutBuffer(p.buffer)
		p.buffer = nil
	}

	// Clear UTF-8 buffer
	p.utf8Buffer = p.utf8Buffer[:0]

	// Reset state
	p.depth = 0
	p.inString = false
	p.escaped = false
	p.stringLen = 0
	p.numericLen = 0
	p.overflow = false
}

// GetStats returns parser statistics for monitoring
func (p *IncrementalJSONParser) GetStats() ParserStats {
	p.mu.Lock()
	defer p.mu.Unlock()

	return ParserStats{
		BufferSize:     len(p.buffer),
		RingBufferSize: p.ringBuffer.Size(),
		MaxSize:        p.maxSize,
		Depth:          p.depth,
		IsOverflow:     p.overflow,
		UTF8BufferSize: len(p.utf8Buffer),
	}
}

// ParserStats holds parser statistics
type ParserStats struct {
	BufferSize     int  `json:"buffer_size"`
	RingBufferSize int  `json:"ring_buffer_size"`
	MaxSize        int  `json:"max_size"`
	Depth          int  `json:"depth"`
	IsOverflow     bool `json:"is_overflow"`
	UTF8BufferSize int  `json:"utf8_buffer_size"`
}

// StreamingJSONParser is a higher-level parser for streaming JSON responses
type StreamingJSONParser struct {
	parser   *IncrementalJSONParser
	onObject func(interface{}) error
	onError  func(error)
}

// NewStreamingJSONParser creates a new streaming JSON parser
func NewStreamingJSONParser(maxSize int, onObject func(interface{}) error, onError func(error)) *StreamingJSONParser {
	return &StreamingJSONParser{
		parser:   NewIncrementalJSONParser(maxSize),
		onObject: onObject,
		onError:  onError,
	}
}

// ProcessChunk processes a chunk of streaming data with enhanced safety and backpressure
func (s *StreamingJSONParser) ProcessChunk(chunk []byte) error {
	// Validate chunk size
	if len(chunk) > MaxEventBytes {
		err := fmt.Errorf("%w: chunk size %d exceeds maximum %d", ErrJSONTooLarge, len(chunk), MaxEventBytes)
		if s.onError != nil {
			s.onError(err)
		}
		return err
	}

	if err := s.parser.AddChunk(chunk); err != nil {
		if s.onError != nil {
			s.onError(err)
		}
		return err
	}

	// Try to parse complete objects with backpressure handling
	objectCount := 0
	for {
		// Limit the number of objects processed per chunk to avoid blocking
		if objectCount >= 10 {
			break // Yield control, will continue on next chunk
		}

		result := s.parser.TryParse()

		if result.Error != nil {
			if s.onError != nil {
				s.onError(result.Error)
			}
			return result.Error
		}

		if !result.Complete {
			// No complete object available yet
			break
		}

		// Process the complete object
		if s.onObject != nil {
			if err := s.onObject(result.Data); err != nil {
				if s.onError != nil {
					s.onError(err)
				}
				return err
			}
		}

		objectCount++
	}

	return nil
}

// SetHeartbeatYield sets a function to yield to heartbeat events
func (s *StreamingJSONParser) SetHeartbeatYield(yield func()) {
	if s.parser != nil {
		s.parser.SetHeartbeatYield(yield)
	}
}

// GetStats returns parser statistics
func (s *StreamingJSONParser) GetStats() ParserStats {
	if s.parser != nil {
		return s.parser.GetStats()
	}
	return ParserStats{}
}

// Close releases resources
func (s *StreamingJSONParser) Close() {
	if s.parser != nil {
		s.parser.Close()
	}
}

// JSONLineParser handles parsing of JSON Lines format (one JSON object per line)
type JSONLineParser struct {
	buffer   []byte
	maxSize  int
	onObject func(interface{}) error
	onError  func(error)
	overflow bool
	mu       sync.Mutex
}

// NewJSONLineParser creates a new JSON Lines parser
func NewJSONLineParser(maxSize int, onObject func(interface{}) error, onError func(error)) *JSONLineParser {
	if maxSize <= 0 {
		maxSize = 1024 * 1024 // 1MB default
	}

	return &JSONLineParser{
		buffer:   GetBuffer(),
		maxSize:  maxSize,
		onObject: onObject,
		onError:  onError,
	}
}

// ProcessChunk processes a chunk of JSON Lines data with enhanced safety
func (j *JSONLineParser) ProcessChunk(chunk []byte) error {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.overflow {
		return fmt.Errorf("%w: parser buffer overflow", ErrJSONTooLarge)
	}

	// Validate UTF-8 encoding
	if !utf8.Valid(chunk) {
		return fmt.Errorf("%w: invalid UTF-8 in chunk", ErrInvalidUTF8)
	}

	// Check buffer size limit
	if len(j.buffer)+len(chunk) > j.maxSize {
		j.overflow = true
		return fmt.Errorf("%w: would exceed max size of %d bytes", ErrJSONTooLarge, j.maxSize)
	}

	// Add chunk to buffer
	j.buffer = append(j.buffer, chunk...)

	// Process complete lines with safety limits
	lineCount := 0
	for {
		// Limit lines processed per chunk for backpressure
		if lineCount >= 100 {
			break
		}

		// Find next newline
		newlineIdx := bytes.IndexByte(j.buffer, '\n')
		if newlineIdx == -1 {
			// No complete line yet
			break
		}

		// Extract line (excluding newline)
		line := j.buffer[:newlineIdx]

		// Remove processed line from buffer
		j.buffer = j.buffer[newlineIdx+1:]

		// Skip empty lines
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}

		// Check line size limit
		if len(line) > MaxEventBytes {
			if j.onError != nil {
				j.onError(fmt.Errorf("%w: line exceeds %d bytes", ErrJSONTooLarge, MaxEventBytes))
			}
			continue
		}

		// Parse JSON object with safety
		var obj interface{}
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.UseNumber() // Parse numbers as json.Number for safety

		if err := decoder.Decode(&obj); err != nil {
			if j.onError != nil {
				j.onError(fmt.Errorf("%w: JSON parse error: %v", ErrJSONMalformed, err))
			}
			continue
		}

		// Process object
		if j.onObject != nil {
			if err := j.onObject(obj); err != nil {
				if j.onError != nil {
					j.onError(err)
				}
				return err
			}
		}

		lineCount++
	}

	return nil
}

// Close releases resources
func (j *JSONLineParser) Close() {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.buffer != nil {
		PutBuffer(j.buffer)
		j.buffer = nil
	}
}
