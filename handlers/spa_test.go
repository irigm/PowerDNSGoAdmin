package handlers

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func newTestAssets(t *testing.T) fs.FS {
	t.Helper()
	return fstest.MapFS{
		"index.html":              {Data: []byte("<!doctype html><div id=app></div>")},
		"assets/index-abc123.js":  {Data: []byte("console.log(1)")},
		"assets/index-abc123.css": {Data: []byte("body{}")},
		"favicon.svg":             {Data: []byte("<svg/>")},
	}
}

func TestSPAServesIndexForClientRoutes(t *testing.T) {
	h := SPAHandler(newTestAssets(t))

	for _, route := range []string{"/", "/zones", "/zones/example.org.", "/audit", "/users", "/profile", "/deep/link"} {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", route, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("%s: want html, got %q", route, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
			t.Fatalf("%s: index must not be cached, got %q", route, cc)
		}
		if !strings.Contains(rec.Body.String(), "id=app") {
			t.Fatalf("%s: body is not index.html", route)
		}
	}
}

func TestSPAServesHashedAssetsWithImmutableCache(t *testing.T) {
	h := SPAHandler(newTestAssets(t))

	req := httptest.NewRequest(http.MethodGet, "/assets/index-abc123.js", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("asset body wrong: %q", rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("assets must be immutable, got %q", cc)
	}
}

func TestSPAMissingAssetIs404NotHTML(t *testing.T) {
	h := SPAHandler(newTestAssets(t))

	for _, missing := range []string{"/assets/index-zzz.js", "/favicon.ico"} {
		req := httptest.NewRequest(http.MethodGet, missing, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: want 404, got %d", missing, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "id=app") {
			t.Fatalf("%s: must not fall back to index.html", missing)
		}
	}
}

func TestSPARejectsNonGet(t *testing.T) {
	h := SPAHandler(newTestAssets(t))

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("want 405, got %d", rec.Code)
	}
}

func TestSPAWithNilAssetsServesPlaceholder(t *testing.T) {
	h := SPAHandler(nil)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "npm run build") {
		t.Fatalf("placeholder must explain how to build the SPA, got %q", rec.Body.String())
	}
}

func TestSPAPathTraversalIsRejected(t *testing.T) {
	h := SPAHandler(newTestAssets(t))

	req := httptest.NewRequest(http.MethodGet, "/assets/../../etc/passwd", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
		t.Fatalf("unexpected status %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "root:") {
		t.Fatal("path traversal must not leak files outside the SPA root")
	}
}
