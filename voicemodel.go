package main

// Voice model cache for PRGrok's Narrate.
//
// The Kokoro model (about 80 MB) is fetched by the browser from Hugging Face.
// A browser keeps it per origin, and px0's origin changes with its port, so it
// was downloaded again and again. The page now asks px0 instead
// (/api/prgrok/voicemodel/...): the first request streams the file from
// Hugging Face to the browser while saving it in ~/.prgrok/cache/voicemodels/,
// and every later one, from any port, any project, is served from disk.

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	voiceModelRoute = "/api/prgrok/voicemodel/"
	voiceModelHost  = "https://huggingface.co/"
	voiceModelRepo  = "onnx-community/Kokoro-82M-v1.0-ONNX" // the only repository this will fetch
)

// voiceModelDir is where the models are kept: ~/.prgrok/cache/voicemodels. A
// variable so tests can point it elsewhere.
var voiceModelDir = func() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".prgrok", "cache", "voicemodels")
	}
	return filepath.Join(os.TempDir(), "prgrok-cache", "voicemodels")
}

var (
	voiceRevRe  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	voiceFileRe = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)
)

// voiceModelClient has no overall timeout: the file is large and is streamed. A
// variable so tests can stub the network.
var voiceModelClient = &http.Client{}

// voiceModelPath checks rel, "<org>/<model>/resolve/<rev>/<file>", and returns
// the file's place in the cache. Anything but the one allowed repository, and any
// path that could leave the cache directory, is refused.
func voiceModelPath(rel string) (string, bool) {
	rest, ok := strings.CutPrefix(rel, voiceModelRepo+"/resolve/")
	if !ok {
		return "", false
	}
	rev, file, ok := strings.Cut(rest, "/")
	if !ok || !voiceRevRe.MatchString(rev) || rev == "." || rev == ".." || !voiceFileRe.MatchString(file) {
		return "", false
	}
	for _, part := range strings.Split(file, "/") {
		if part == ".." || part == "." {
			return "", false
		}
	}
	return filepath.Join(voiceModelDir(), filepath.FromSlash(voiceModelRepo), rev, filepath.FromSlash(file)), true
}

func (s *Server) handleVoiceModel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		fail(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, s.routePath(voiceModelRoute))
	path, ok := voiceModelPath(rel)
	if !ok {
		fail(w, http.StatusNotFound, "not a voice model file")
		return
	}
	if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("Content-Type", voiceContentType(path))
		http.ServeFile(w, r, path)
		return
	}
	if r.Method == http.MethodHead {
		fail(w, http.StatusNotFound, "not downloaded yet")
		return
	}
	voiceModelFetch(w, rel, path)
}

func voiceContentType(path string) string {
	if strings.HasSuffix(path, ".json") {
		return "application/json"
	}
	return "application/octet-stream"
}

// voiceModelFetch streams the file from Hugging Face to the browser and into the
// cache at once, so the page shows real download progress. The copy to disk
// finishes even if the browser goes away, and the file only appears in the
// cache, whole, once it is complete.
func voiceModelFetch(w http.ResponseWriter, rel, path string) {
	req, err := http.NewRequest(http.MethodGet, voiceModelHost+rel, nil)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp, err := voiceModelClient.Do(req)
	if err != nil {
		fail(w, http.StatusBadGateway, "cannot reach Hugging Face: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fail(w, resp.StatusCode, "Hugging Face answered "+resp.Status)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fail(w, http.StatusInternalServerError, "cannot create the voice model cache: "+err.Error())
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".download-*")
	if err != nil {
		fail(w, http.StatusInternalServerError, "cannot write the voice model cache: "+err.Error())
		return
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	w.Header().Set("Content-Type", voiceContentType(path))
	if resp.ContentLength >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}
	n, err := io.Copy(&voiceTee{file: tmp, w: w}, resp.Body)
	if cerr := tmp.Close(); err == nil && cerr == nil && (resp.ContentLength < 0 || n == resp.ContentLength) {
		os.Rename(tmp.Name(), path)
	}
}

// voiceTee writes to the cache file and to the browser, and keeps writing to
// the file when the browser has gone.
type voiceTee struct {
	file *os.File
	w    http.ResponseWriter
	gone bool
	last time.Time
}

func (t *voiceTee) Write(p []byte) (int, error) {
	n, err := t.file.Write(p)
	if err != nil {
		return n, err
	}
	if !t.gone {
		if _, werr := t.w.Write(p); werr != nil {
			t.gone = true
		} else if f, ok := t.w.(http.Flusher); ok && time.Since(t.last) > 100*time.Millisecond {
			f.Flush()
			t.last = time.Now()
		}
	}
	return n, nil
}
