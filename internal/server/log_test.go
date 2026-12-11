package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// What pages ask for on their own is logged at DEBUG; page loads, actions
// and failures at INFO.
func TestRequestLogLevels(t *testing.T) {
	srv := exampleServer(t)
	var buf bytes.Buffer
	srv.log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h := srv.Handler()
	for _, c := range []struct {
		req   *http.Request
		level string
	}{
		{httptest.NewRequest(http.MethodGet, "/_/static/htmx.min.js", nil), "DEBUG"},
		{httptest.NewRequest(http.MethodGet, "/ex/_/static/htmx.min.js", nil), "DEBUG"},
		{httptest.NewRequest(http.MethodGet, "/ex/_/cells/ops-0", nil), "DEBUG"},
		{httptest.NewRequest(http.MethodGet, "/ex/_/cells/history-chart2?w=400&h=200", nil), "DEBUG"},
		{httptest.NewRequest(http.MethodGet, "/healthz", nil), "DEBUG"},
		{httptest.NewRequest(http.MethodGet, "/ex/ops", nil), "INFO"},
		{httptest.NewRequest(http.MethodGet, "/", nil), "INFO"},
		{htmxPost("/ex/_/action/shields"), "INFO"},
		{httptest.NewRequest(http.MethodGet, "/ex/_/cells/nothing-here", nil), "INFO"}, // 404
		{httptest.NewRequest(http.MethodGet, "/_/static/nothing.js", nil), "INFO"},     // 404
	} {
		buf.Reset()
		h.ServeHTTP(httptest.NewRecorder(), c.req)
		line := buf.String()
		if !strings.Contains(line, "msg=request") || !strings.Contains(line, "level="+c.level+" ") {
			t.Errorf("%s %s: logged %q, want level %s", c.req.Method, c.req.URL.Path, strings.TrimSpace(line), c.level)
		}
	}
}
