// Package xerrors provides enhanced error handling with stack traces,
// structured error codes, and contextual metadata for Go applications.
//
// This package is designed to be fully compatible with the standard library's
// errors package while providing additional observability features essential
// for production systems.
//
// Key features:
//   - Full compatibility with errors.Is, errors.As, and errors.Unwrap
//   - Stack trace capture with deduplication (only at the deepest point)
//   - Structured error codes mappable to HTTP and gRPC status codes
//   - Contextual metadata attachment for structured logging
//   - Separation of developer and user-facing messages
//   - Zero reflection in hot paths for optimal performance
//   - Native integration with log/slog for structured logging
package xerrors

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"strings"
)

// stackDepth is the maximum number of frames to capture in a stack trace.
const stackDepth = 32

// Frame represents a single stack frame.
type Frame struct {
	Function string
	File     string
	Line     int
}

// String returns a formatted string representation of the frame.
func (f Frame) String() string {
	return fmt.Sprintf("%s\n\t%s:%d", f.Function, f.File, f.Line)
}

// stack represents a captured stack trace.
type stack struct {
	pcs    []uintptr
	frames []Frame // lazily initialized
}

// captureStack captures the current stack trace, skipping the specified number of frames.
func captureStack(skip int) *stack {
	pcs := make([]uintptr, stackDepth)
	n := runtime.Callers(skip+2, pcs) // +2 for Callers itself and captureStack
	if n == 0 {
		return nil
	}
	return &stack{pcs: pcs[:n]}
}

// Frames returns the stack frames. This is lazily computed on first access.
func (s *stack) Frames() []Frame {
	if s == nil || len(s.pcs) == 0 {
		return nil
	}
	if s.frames != nil {
		return s.frames
	}

	frames := runtime.CallersFrames(s.pcs)
	s.frames = make([]Frame, 0, len(s.pcs))
	for {
		frame, more := frames.Next()
		s.frames = append(s.frames, Frame{
			Function: frame.Function,
			File:     frame.File,
			Line:     frame.Line,
		})
		if !more {
			break
		}
	}
	return s.frames
}

// Field represents a key-value pair of metadata.
type Field struct {
	Key   string
	Value any
}

// Error is the core error type that provides enhanced error handling capabilities.
// It implements the error interface and is compatible with errors.Is, errors.As, and errors.Unwrap.
type Error struct {
	msg      string  // developer-facing message
	userMsg  string  // user-facing message (safe to display to end users)
	code     Code    // structured error code
	cause    error   // wrapped error
	stack    *stack  // stack trace (only captured at the deepest level)
	metadata []Field // contextual key-value pairs
}

// Error returns the error message. This is the developer-facing message.
func (e *Error) Error() string {
	if e.cause != nil {
		return e.msg + ": " + e.cause.Error()
	}
	return e.msg
}

// Unwrap returns the underlying error for use with errors.Is and errors.As.
func (e *Error) Unwrap() error {
	return e.cause
}

// Code returns the error code.
func (e *Error) Code() Code {
	return e.code
}

// UserMessage returns the user-facing message.
// If no user message is set, it returns a generic message based on the error code.
func (e *Error) UserMessage() string {
	if e.userMsg != "" {
		return e.userMsg
	}
	// Return a generic message based on the code
	switch e.code {
	case CodeNotFound:
		return "The requested resource was not found."
	case CodeInvalidArgument:
		return "The request contains invalid arguments."
	case CodePermissionDenied:
		return "You do not have permission to perform this action."
	case CodeUnauthenticated:
		return "Authentication is required."
	case CodeResourceExhausted:
		return "Too many requests. Please try again later."
	case CodeUnavailable:
		return "The service is temporarily unavailable. Please try again later."
	case CodeInternal:
		return "An internal error occurred. Please try again later."
	default:
		return "An unexpected error occurred."
	}
}

// Metadata returns the contextual metadata attached to this error.
func (e *Error) Metadata() []Field {
	return e.metadata
}

// StackTrace returns the stack trace frames.
// Returns nil if no stack trace was captured.
func (e *Error) StackTrace() []Frame {
	if e.stack == nil {
		return nil
	}
	return e.stack.Frames()
}

// Format implements fmt.Formatter for custom error formatting.
//
//	%s    just the error message
//	%v    error message with cause chain
//	%+v   error message with full stack trace
func (e *Error) Format(s fmt.State, verb rune) {
	switch verb {
	case 's':
		fmt.Fprint(s, e.msg)
	case 'v':
		if s.Flag('+') {
			fmt.Fprintf(s, "[%s] %s", e.code.String(), e.Error())
			if e.stack != nil {
				for _, frame := range e.stack.Frames() {
					fmt.Fprintf(s, "\n%s", frame.String())
				}
			}
		} else {
			fmt.Fprintf(s, "[%s] %s", e.code.String(), e.Error())
		}
	case 'q':
		fmt.Fprintf(s, "%q", e.Error())
	}
}

// Option is a functional option for configuring errors.
type Option func(*Error)

// WithCode sets the error code.
func WithCode(code Code) Option {
	return func(e *Error) {
		e.code = code
	}
}

// WithUserMessage sets the user-facing message.
// This message is safe to display to end users.
func WithUserMessage(msg string) Option {
	return func(e *Error) {
		e.userMsg = msg
	}
}

// WithValue adds a key-value pair of metadata to the error.
// This metadata will be included in structured logs.
func WithValue(key string, value any) Option {
	return func(e *Error) {
		e.metadata = append(e.metadata, Field{Key: key, Value: value})
	}
}

// WithValues adds multiple key-value pairs of metadata to the error.
func WithValues(fields ...Field) Option {
	return func(e *Error) {
		e.metadata = append(e.metadata, fields...)
	}
}

// New creates a new error with the given message and options.
// A stack trace is captured at the point of creation.
func New(msg string, opts ...Option) error {
	e := &Error{
		msg:   msg,
		code:  CodeUnknown,
		stack: captureStack(1),
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// Errorf creates a new error with a formatted message.
// A stack trace is captured at the point of creation.
func Errorf(format string, args ...any) error {
	e := &Error{
		msg:   fmt.Sprintf(format, args...),
		code:  CodeUnknown,
		stack: captureStack(1),
	}
	return e
}

// hasStack checks if any error in the chain already has a stack trace.
func hasStack(err error) bool {
	for e := err; e != nil; {
		if xe, ok := e.(*Error); ok && xe.stack != nil {
			return true
		}
		if u, ok := e.(interface{ Unwrap() error }); ok {
			e = u.Unwrap()
			continue
		}
		if u, ok := e.(interface{ Unwrap() []error }); ok {
			if slices.ContainsFunc(u.Unwrap(), hasStack) {
				return true
			}
		}
		break
	}
	return false
}

// Wrap wraps an existing error with additional context.
// If the wrapped error already has a stack trace, no new stack trace is captured
// (preserving the deepest stack trace only).
func Wrap(err error, msg string, opts ...Option) error {
	if err == nil {
		return nil
	}

	e := &Error{
		msg:   msg,
		code:  CodeUnknown,
		cause: err,
	}

	// Only capture stack if the underlying error doesn't have one
	if !hasStack(err) {
		e.stack = captureStack(1)
	}

	// Apply options
	for _, opt := range opts {
		opt(e)
	}

	// If no code was set, try to inherit from the wrapped error
	if e.code == CodeUnknown {
		if code := GetCode(err); code != CodeUnknown {
			e.code = code
		}
	}

	return e
}

// Wrapf wraps an existing error with a formatted message.
func Wrapf(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	return Wrap(err, fmt.Sprintf(format, args...))
}

// Is reports whether any error in err's chain matches target.
// This is a convenience wrapper around errors.Is.
func Is(err, target error) bool {
	return errors.Is(err, target)
}

// As finds the first error in err's chain that matches target.
// This is a convenience wrapper around errors.As.
func As[T error](err error) (T, bool) {
	var target T
	ok := errors.As(err, &target)
	return target, ok
}

// Unwrap returns the result of calling the Unwrap method on err.
// This is a convenience wrapper around errors.Unwrap.
func Unwrap(err error) error {
	return errors.Unwrap(err)
}

// Join returns an error that wraps the given errors.
// This is a convenience wrapper around errors.Join.
func Join(errs ...error) error {
	return errors.Join(errs...)
}

// GetUserMessage extracts the user-facing message from an error.
// It traverses the error chain to find the first error with a user message.
func GetUserMessage(err error) string {
	if err == nil {
		return ""
	}

	for e := err; e != nil; {
		if xe, ok := e.(*Error); ok {
			if msg := xe.UserMessage(); msg != "" {
				return msg
			}
		}
		if u, ok := e.(interface{ Unwrap() error }); ok {
			e = u.Unwrap()
			continue
		}
		break
	}
	return "An unexpected error occurred."
}

// GetStackTrace extracts the stack trace from an error chain.
// It finds the deepest error with a stack trace.
func GetStackTrace(err error) []Frame {
	if err == nil {
		return nil
	}

	var deepestStack []Frame
	for e := err; e != nil; {
		if xe, ok := e.(*Error); ok && xe.stack != nil {
			deepestStack = xe.stack.Frames()
		}
		if u, ok := e.(interface{ Unwrap() error }); ok {
			e = u.Unwrap()
			continue
		}
		break
	}
	return deepestStack
}

// GetMetadata extracts all metadata from an error chain.
// Metadata from outer errors comes first.
func GetMetadata(err error) []Field {
	if err == nil {
		return nil
	}

	var allFields []Field
	for e := err; e != nil; {
		if xe, ok := e.(*Error); ok {
			allFields = append(allFields, xe.metadata...)
		}
		if u, ok := e.(interface{ Unwrap() error }); ok {
			e = u.Unwrap()
			continue
		}
		break
	}
	return allFields
}

// Attr returns a slog.Attr containing structured error information.
// This is the primary integration point with log/slog.
func Attr(err error) slog.Attr {
	if err == nil {
		return slog.Attr{}
	}

	attrs := []any{
		slog.String("message", err.Error()),
		slog.String("code", GetCode(err).String()),
		slog.Int("http_status", GetCode(err).HTTPStatus()),
	}

	// Add user message if available
	if userMsg := GetUserMessage(err); userMsg != "" {
		attrs = append(attrs, slog.String("user_message", userMsg))
	}

	// Add metadata
	if metadata := GetMetadata(err); len(metadata) > 0 {
		metaAttrs := make([]any, 0, len(metadata))
		for _, f := range metadata {
			metaAttrs = append(metaAttrs, slog.Any(f.Key, f.Value))
		}
		attrs = append(attrs, slog.Group("metadata", metaAttrs...))
	}

	// Add stack trace
	if stack := GetStackTrace(err); len(stack) > 0 {
		stackStrs := make([]string, len(stack))
		for i, frame := range stack {
			stackStrs[i] = frame.String()
		}
		attrs = append(attrs, slog.String("stack", strings.Join(stackStrs, "\n")))
	}

	return slog.Group("error", attrs...)
}

// LogValue implements slog.LogValuer for Error.
// This allows errors to be logged directly with slog.
func (e *Error) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("message", e.Error()),
		slog.String("code", e.code.String()),
		slog.Int("http_status", e.code.HTTPStatus()),
	}

	if e.userMsg != "" {
		attrs = append(attrs, slog.String("user_message", e.userMsg))
	}

	if len(e.metadata) > 0 {
		metaAttrs := make([]any, 0, len(e.metadata))
		for _, f := range e.metadata {
			metaAttrs = append(metaAttrs, slog.Any(f.Key, f.Value))
		}
		attrs = append(attrs, slog.Group("metadata", metaAttrs...))
	}

	if e.stack != nil {
		frames := e.stack.Frames()
		stackStrs := make([]string, len(frames))
		for i, frame := range frames {
			stackStrs[i] = frame.String()
		}
		attrs = append(attrs, slog.String("stack", strings.Join(stackStrs, "\n")))
	}

	return slog.GroupValue(attrs...)
}

// FormatStack returns a formatted string representation of the stack trace.
func FormatStack(err error) string {
	frames := GetStackTrace(err)
	if len(frames) == 0 {
		return ""
	}

	var sb strings.Builder
	for i, frame := range frames {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(frame.String())
	}
	return sb.String()
}

// HTTPError is a helper interface for HTTP error responses.
type HTTPError interface {
	error
	HTTPStatus() int
	UserMessage() string
}

// ToHTTPError converts any error to an HTTPError-compatible response.
// This is useful for HTTP handlers.
func ToHTTPError(err error) (status int, userMsg string, code Code) {
	if err == nil {
		return 200, "", CodeOK
	}

	code = GetCode(err)
	status = code.HTTPStatus()
	userMsg = GetUserMessage(err)

	return status, userMsg, code
}

// Sentinel creates a sentinel error with the given message and code.
// Sentinel errors should be defined as package-level variables and used with errors.Is.
func Sentinel(msg string, code Code) error {
	return &Error{
		msg:  msg,
		code: code,
	}
}
