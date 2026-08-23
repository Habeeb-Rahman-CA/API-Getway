package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"strings"

	"api-gateway/metrics"
)

func GenerateRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func GetClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	if xreal := r.Header.Get("X-Real-IP"); xreal != "" {
		return strings.TrimSpace(xreal)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

type StatusCapturingResponseWriter struct {
	http.ResponseWriter
	StatusCode int
	Written    bool
}

func (w *StatusCapturingResponseWriter) WriteHeader(code int) {
	if !w.Written {
		w.StatusCode = code
		w.Written = true
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *StatusCapturingResponseWriter) Write(b []byte) (int, error) {
	if !w.Written {
		w.StatusCode = http.StatusOK
		w.Written = true
	}
	return w.ResponseWriter.Write(b)
}

func RecordRequestLog(event metrics.LogEvent) {
	metrics.GetStore().RecordLog(event)
}
