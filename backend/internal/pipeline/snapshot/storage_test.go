package snapshot

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUpload(t *testing.T) {
	gzippedSnapshot := []byte{0x1f, 0x8b, 1, 2, 3}
	var gotRequest *http.Request
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotRequest, gotBody = request, must(io.ReadAll(request.Body))
		if request.Header.Get("apikey") == "wrong" {
			http.Error(writer, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		}
	}))
	defer server.Close()

	storage := Storage{ProjectURL: server.URL + "/", SecretKey: "service-key"}
	if err := storage.upload(context.Background(), gzippedSnapshot); err != nil {
		t.Fatal(err)
	}
	if gotRequest.Method != http.MethodPost || gotRequest.URL.Path != "/storage/v1/object/snapshots/snapshot.json.gz" {
		t.Errorf("request %s %s", gotRequest.Method, gotRequest.URL.Path)
	}
	for header, want := range map[string]string{
		"Authorization": "Bearer service-key", "apikey": "service-key",
		"Content-Type": "application/gzip", "x-upsert": "true",
	} {
		if gotRequest.Header.Get(header) != want {
			t.Errorf("%s = %q, want %q", header, gotRequest.Header.Get(header), want)
		}
	}
	if !bytes.Equal(gotBody, gzippedSnapshot) {
		t.Errorf("body %v", gotBody)
	}
	if gotPublicURL := storage.publicURL(); gotPublicURL != server.URL+"/storage/v1/object/public/snapshots/snapshot.json.gz" {
		t.Errorf("public URL %s", gotPublicURL)
	}

	storage.SecretKey = "wrong"
	if err := storage.upload(context.Background(), gzippedSnapshot); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("rejected upload: %v", err)
	}
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
