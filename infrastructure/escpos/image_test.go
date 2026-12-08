package escpos

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLogoDownloadRejectsHTTPErrorBeforeDecoding(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("not a logo"))
	}))
	defer server.Close()
	if _, err := loadImage(server.URL); err == nil || err.Error() != "logo request returned HTTP 404" {
		t.Fatalf("unexpected error: %v", err)
	}
}
func TestLogoDownloadRejectsOversizedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, 4*1024*1024+1)) }))
	defer server.Close()
	if _, err := loadImage(server.URL); err == nil || err.Error() != "logo exceeds 4 MiB" {
		t.Fatalf("unexpected error: %v", err)
	}
}
