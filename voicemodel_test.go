package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVoiceModelPathAllowsOnlyTheKokoroRepo(t *testing.T) {
	dir := t.TempDir()
	old := voiceModelDir
	voiceModelDir = func() string { return dir }
	defer func() { voiceModelDir = old }()
	good := voiceModelRepo + "/resolve/main/onnx/model_quantized.onnx"
	p, ok := voiceModelPath(good)
	want := filepath.Join(dir, "onnx-community", "Kokoro-82M-v1.0-ONNX", "main", "onnx", "model_quantized.onnx")
	if !ok || p != want {
		t.Fatalf("path = %q, %v; want %q", p, ok, want)
	}
	for _, bad := range []string{
		"evil/model/resolve/main/x.onnx",
		voiceModelRepo + "/resolve/main/../../../etc/passwd",
		voiceModelRepo + "/resolve/main/a/../b",
		voiceModelRepo + "/resolve/../x",
		voiceModelRepo + "/resolve/main/",
		voiceModelRepo + "/resolve/main",
		voiceModelRepo + "/resolve/main//x",
		voiceModelRepo + "/resolve/main/.hidden/x",
		voiceModelRepo + "/blob/main/x",
		"",
	} {
		if p, ok := voiceModelPath(bad); ok {
			t.Errorf("%q accepted as %q", bad, p)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func stubVoiceNetwork(t *testing.T, dir string, status int, hits *int) {
	t.Helper()
	oldDir, oldClient := voiceModelDir, voiceModelClient
	voiceModelDir = func() string { return dir }
	voiceModelClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		*hits++
		if !strings.HasPrefix(r.URL.String(), voiceModelHost+voiceModelRepo+"/resolve/main/") {
			t.Errorf("unexpected upstream %s", r.URL)
		}
		return &http.Response{StatusCode: status, ContentLength: 11, Body: io.NopCloser(strings.NewReader("model-bytes")), Header: http.Header{}}, nil
	})}
	t.Cleanup(func() { voiceModelDir, voiceModelClient = oldDir, oldClient })
}

// The first request streams from upstream and saves; the second never touches the network.
func TestVoiceModelServedFromDiskAfterFirstDownload(t *testing.T) {
	dir := t.TempDir()
	hits := 0
	stubVoiceNetwork(t, dir, 200, &hits)
	s := &Server{}
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.handleVoiceModel(rec, httptest.NewRequest(http.MethodGet, voiceModelRoute+voiceModelRepo+"/resolve/main/config.json", nil))
		return rec
	}
	if rec := get(); rec.Code != 200 || rec.Body.String() != "model-bytes" {
		t.Fatalf("first = %d %q", rec.Code, rec.Body.String())
	}
	if rec := get(); rec.Code != 200 || rec.Body.String() != "model-bytes" || hits != 1 {
		t.Fatalf("second = %d %q, upstream hits %d", rec.Code, rec.Body.String(), hits)
	}
	cached := filepath.Join(dir, "onnx-community", "Kokoro-82M-v1.0-ONNX", "main", "config.json")
	if b, err := os.ReadFile(cached); err != nil || string(b) != "model-bytes" {
		t.Fatalf("cache file = %q, %v", b, err)
	}
	entries, _ := os.ReadDir(filepath.Dir(cached))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".download-") {
			t.Errorf("leftover temp file %s", e.Name())
		}
	}
}

func TestVoiceModelUpstreamFailureIsNotCached(t *testing.T) {
	dir := t.TempDir()
	hits := 0
	stubVoiceNetwork(t, dir, 404, &hits)
	rec := httptest.NewRecorder()
	(&Server{}).handleVoiceModel(rec, httptest.NewRequest(http.MethodGet, voiceModelRoute+voiceModelRepo+"/resolve/main/x.bin", nil))
	if rec.Code != 404 {
		t.Fatalf("code = %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "onnx-community", "Kokoro-82M-v1.0-ONNX", "main", "x.bin")); err == nil {
		t.Error("a failed download was cached")
	}
}

// A body shorter than the announced length is a broken download: never kept.
func TestVoiceModelTruncatedDownloadIsNotCached(t *testing.T) {
	dir := t.TempDir()
	hits := 0
	stubVoiceNetwork(t, dir, 200, &hits)
	voiceModelClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: 100, Body: io.NopCloser(strings.NewReader("short")), Header: http.Header{}}, nil
	})
	rec := httptest.NewRecorder()
	(&Server{}).handleVoiceModel(rec, httptest.NewRequest(http.MethodGet, voiceModelRoute+voiceModelRepo+"/resolve/main/m.onnx", nil))
	if _, err := os.Stat(filepath.Join(dir, "onnx-community", "Kokoro-82M-v1.0-ONNX", "main", "m.onnx")); err == nil {
		t.Error("a truncated download was cached")
	}
}
