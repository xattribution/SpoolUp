package telemetry

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// Code is a gRPC status code.
type Code uint32

const (
	CodeOK                 Code = 0
	CodeCanceled           Code = 1
	CodeUnknown            Code = 2
	CodeInvalidArgument    Code = 3
	CodeDeadlineExceeded   Code = 4
	CodeNotFound           Code = 5
	CodeAlreadyExists      Code = 6
	CodePermissionDenied   Code = 7
	CodeResourceExhausted  Code = 8
	CodeFailedPrecondition Code = 9
	CodeAborted            Code = 10
	CodeOutOfRange         Code = 11
	CodeUnimplemented      Code = 12
	CodeInternal           Code = 13
	CodeUnavailable        Code = 14
	CodeDataLoss           Code = 15
	CodeUnauthenticated    Code = 16
)

var codeNames = []string{"OK", "CANCELED", "UNKNOWN", "INVALID_ARGUMENT", "DEADLINE_EXCEEDED", "NOT_FOUND",
	"ALREADY_EXISTS", "PERMISSION_DENIED", "RESOURCE_EXHAUSTED", "FAILED_PRECONDITION", "ABORTED",
	"OUT_OF_RANGE", "UNIMPLEMENTED", "INTERNAL", "UNAVAILABLE", "DATA_LOSS", "UNAUTHENTICATED"}

func (c Code) String() string {
	if int(c) < len(codeNames) {
		return codeNames[c]
	}
	return "Code(" + strconv.Itoa(int(c)) + ")"
}

// RPCError is a call that ended with a gRPC status other than OK.
type RPCError struct {
	Code    Code
	Message string
}

func (e *RPCError) Error() string {
	if e.Message == "" {
		return "telemetry: " + e.Code.String()
	}
	return "telemetry: " + e.Code.String() + ": " + e.Message
}

// dialError marks a failure to open the TCP connection, which is how "the
// game isn't running, or its telemetry is off" looks from here.
type dialError struct{ err error }

func (e *dialError) Error() string { return "telemetry: nothing listening: " + e.err.Error() }
func (e *dialError) Unwrap() error { return e.err }

// IsOffline reports whether err means nothing answered at the address.
func IsOffline(err error) bool {
	var d *dialError
	return errors.As(err, &d)
}

// CodeOf maps an error from this package to a gRPC code: OK for nil, the
// status for an RPCError, UNAVAILABLE when nothing listens, and so on.
func CodeOf(err error) Code {
	var re *RPCError
	switch {
	case err == nil:
		return CodeOK
	case errors.As(err, &re):
		return re.Code
	case IsOffline(err):
		return CodeUnavailable
	case errors.Is(err, context.DeadlineExceeded):
		return CodeDeadlineExceeded
	case errors.Is(err, context.Canceled):
		return CodeCanceled
	}
	return CodeUnknown
}

// grpcFrame wraps a message in gRPC's length prefix: a compressed flag (never
// set here) and a 4-byte big-endian length.
func grpcFrame(msg []byte) []byte {
	b := make([]byte, 5+len(msg))
	binary.BigEndian.PutUint32(b[1:5], uint32(len(msg)))
	copy(b[5:], msg)
	return b
}

// headerStatus checks the response headers. done is true for a
// "trailers-only" response, where the status came in the headers and there is
// no body; err is then nil only for OK.
func headerStatus(resp *http.Response) (done bool, err error) {
	if resp.StatusCode != http.StatusOK {
		return true, &RPCError{Code: httpCode(resp.StatusCode), Message: "HTTP " + resp.Status}
	}
	if s := resp.Header.Get("Grpc-Status"); s != "" {
		return true, statusError(s, resp.Header.Get("Grpc-Message"))
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/grpc") {
		return true, &RPCError{Code: CodeUnknown, Message: "not a gRPC response (content-type " + strconv.Quote(ct) + ")"}
	}
	return false, nil
}

// trailerStatus reads the status from the trailers, which Go fills in once
// the body has been read to its end.
func trailerStatus(resp *http.Response) error {
	s := resp.Trailer.Get("Grpc-Status")
	if s == "" {
		return &RPCError{Code: CodeUnknown, Message: "the response ended without a grpc-status"}
	}
	return statusError(s, resp.Trailer.Get("Grpc-Message"))
}

func statusError(status, message string) error {
	n, err := strconv.ParseUint(strings.TrimSpace(status), 10, 32)
	if err != nil {
		return &RPCError{Code: CodeUnknown, Message: "bad grpc-status " + strconv.Quote(status)}
	}
	if n == 0 {
		return nil
	}
	return &RPCError{Code: Code(n), Message: decodeGRPCMessage(message)}
}

// httpCode is gRPC's mapping for an HTTP status that came instead of a gRPC
// answer, typically from something other than the game on the port.
func httpCode(status int) Code {
	switch status {
	case http.StatusBadRequest:
		return CodeInternal
	case http.StatusUnauthorized:
		return CodeUnauthenticated
	case http.StatusForbidden:
		return CodePermissionDenied
	case http.StatusNotFound:
		return CodeUnimplemented
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return CodeUnavailable
	}
	return CodeUnknown
}

// decodeGRPCMessage undoes grpc-message's percent-encoding; a malformed
// escape is kept as it is, as the gRPC spec asks.
func decodeGRPCMessage(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// EncodeGRPCMessage percent-encodes a status message for the grpc-message
// header, for servers such as the mock game.
func EncodeGRPCMessage(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c <= 0x7e && c != '%' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}
