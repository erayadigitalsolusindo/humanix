package ias

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteRemoteErrScope(t *testing.T) {
	w := httptest.NewRecorder()
	writeRemoteErr(w, "uji", &APIError{Status: 403, Body: `{"error":"insufficient_scope"}`})
	if w.Code != 424 || !strings.Contains(w.Body.String(), "HR-IAS-008") {
		t.Fatalf("dapat %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	writeRemoteErr(w, "uji", &APIError{Status: 404, Body: "404 page not found"})
	if w.Code != 424 || !strings.Contains(w.Body.String(), "HR-IAS-009") {
		t.Fatalf("IAS lama: %d %s", w.Code, w.Body)
	}
}
