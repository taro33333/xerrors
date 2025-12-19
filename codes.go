package xerrors

import "net/http"

// Code represents a canonical error code that can be mapped to HTTP and gRPC status codes.
// The design follows gRPC's canonical error codes for consistency across protocols.
type Code uint32

// Canonical error codes aligned with gRPC status codes.
// See: https://grpc.github.io/grpc/core/md_doc_statuscodes.html
const (
	// CodeOK indicates the operation was successful.
	CodeOK Code = 0

	// CodeCanceled indicates the operation was canceled.
	CodeCanceled Code = 1

	// CodeUnknown indicates an unknown error occurred.
	CodeUnknown Code = 2

	// CodeInvalidArgument indicates the client specified an invalid argument.
	CodeInvalidArgument Code = 3

	// CodeDeadlineExceeded indicates the deadline expired before the operation completed.
	CodeDeadlineExceeded Code = 4

	// CodeNotFound indicates the requested entity was not found.
	CodeNotFound Code = 5

	// CodeAlreadyExists indicates the entity already exists.
	CodeAlreadyExists Code = 6

	// CodePermissionDenied indicates the caller does not have permission.
	CodePermissionDenied Code = 7

	// CodeResourceExhausted indicates some resource has been exhausted.
	CodeResourceExhausted Code = 8

	// CodeFailedPrecondition indicates the operation was rejected because the
	// system is not in a state required for the operation's execution.
	CodeFailedPrecondition Code = 9

	// CodeAborted indicates the operation was aborted.
	CodeAborted Code = 10

	// CodeOutOfRange indicates the operation was attempted past the valid range.
	CodeOutOfRange Code = 11

	// CodeUnimplemented indicates the operation is not implemented.
	CodeUnimplemented Code = 12

	// CodeInternal indicates an internal error.
	CodeInternal Code = 13

	// CodeUnavailable indicates the service is currently unavailable.
	CodeUnavailable Code = 14

	// CodeDataLoss indicates unrecoverable data loss or corruption.
	CodeDataLoss Code = 15

	// CodeUnauthenticated indicates the request does not have valid authentication credentials.
	CodeUnauthenticated Code = 16
)

// String returns the string representation of the code.
func (c Code) String() string {
	switch c {
	case CodeOK:
		return "OK"
	case CodeCanceled:
		return "Canceled"
	case CodeUnknown:
		return "Unknown"
	case CodeInvalidArgument:
		return "InvalidArgument"
	case CodeDeadlineExceeded:
		return "DeadlineExceeded"
	case CodeNotFound:
		return "NotFound"
	case CodeAlreadyExists:
		return "AlreadyExists"
	case CodePermissionDenied:
		return "PermissionDenied"
	case CodeResourceExhausted:
		return "ResourceExhausted"
	case CodeFailedPrecondition:
		return "FailedPrecondition"
	case CodeAborted:
		return "Aborted"
	case CodeOutOfRange:
		return "OutOfRange"
	case CodeUnimplemented:
		return "Unimplemented"
	case CodeInternal:
		return "Internal"
	case CodeUnavailable:
		return "Unavailable"
	case CodeDataLoss:
		return "DataLoss"
	case CodeUnauthenticated:
		return "Unauthenticated"
	default:
		return "Unknown"
	}
}

// HTTPStatus returns the corresponding HTTP status code.
// The mapping follows standard conventions used by gRPC-gateway and similar projects.
func (c Code) HTTPStatus() int {
	switch c {
	case CodeOK:
		return http.StatusOK
	case CodeCanceled:
		return http.StatusRequestTimeout // 408: Client closed request
	case CodeUnknown:
		return http.StatusInternalServerError
	case CodeInvalidArgument:
		return http.StatusBadRequest
	case CodeDeadlineExceeded:
		return http.StatusGatewayTimeout
	case CodeNotFound:
		return http.StatusNotFound
	case CodeAlreadyExists:
		return http.StatusConflict
	case CodePermissionDenied:
		return http.StatusForbidden
	case CodeResourceExhausted:
		return http.StatusTooManyRequests
	case CodeFailedPrecondition:
		return http.StatusPreconditionFailed
	case CodeAborted:
		return http.StatusConflict
	case CodeOutOfRange:
		return http.StatusBadRequest
	case CodeUnimplemented:
		return http.StatusNotImplemented
	case CodeInternal:
		return http.StatusInternalServerError
	case CodeUnavailable:
		return http.StatusServiceUnavailable
	case CodeDataLoss:
		return http.StatusInternalServerError
	case CodeUnauthenticated:
		return http.StatusUnauthorized
	default:
		return http.StatusInternalServerError
	}
}

// GRPCCode returns the gRPC status code as uint32.
// This value can be used directly with google.golang.org/grpc/codes.Code.
func (c Code) GRPCCode() uint32 {
	return uint32(c)
}

// IsRetryable returns true if the error is potentially retryable.
func (c Code) IsRetryable() bool {
	switch c {
	case CodeUnavailable, CodeResourceExhausted, CodeAborted, CodeDeadlineExceeded:
		return true
	default:
		return false
	}
}

// coder is an interface for errors that have a code.
type coder interface {
	Code() Code
}

// GetCode extracts the error code from an error.
// It traverses the error chain to find the first error with a code.
// Returns CodeUnknown if no code is found.
func GetCode(err error) Code {
	if err == nil {
		return CodeOK
	}

	for e := err; e != nil; {
		if c, ok := e.(coder); ok {
			return c.Code()
		}
		// Manual unwrap to avoid import cycle and for performance
		if u, ok := e.(interface{ Unwrap() error }); ok {
			e = u.Unwrap()
			continue
		}
		if u, ok := e.(interface{ Unwrap() []error }); ok {
			// For joined errors, check each one
			for _, wrapped := range u.Unwrap() {
				if code := GetCode(wrapped); code != CodeUnknown {
					return code
				}
			}
		}
		break
	}
	return CodeUnknown
}
