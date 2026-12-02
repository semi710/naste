package handlers

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/semi710/nastebin/internal/config"
	"github.com/semi710/nastebin/internal/models"
	"github.com/semi710/nastebin/internal/storage"
)

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{
		DataDir:      dir,
		MaxPasteSize: 10 * 1024 * 1024,
	}
	store, err := storage.NewStore(cfg)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return NewHandler(cfg, store)
}

func TestHealthCheck(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	h.HealthCheck(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Errorf("body = %v", body)
	}
	if _, ok := body["storage_used"].(float64); !ok {
		t.Errorf("expected numeric storage_used, got %v", body["storage_used"])
	}
	if _, ok := body["storage_limit"].(float64); !ok {
		t.Errorf("expected numeric storage_limit, got %v", body["storage_limit"])
	}
}

func TestCreatePaste(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("POST", "/api/paste", strings.NewReader("hello world"))
	req.Host = "paste.example.com"
	w := httptest.NewRecorder()
	h.CreatePaste(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", w.Code, http.StatusCreated, w.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(body["url"], "http://paste.example.com/") {
		t.Errorf("url = %q", body["url"])
	}
}

func TestCreatePasteWithCustomSlug(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("POST", "/api/paste", strings.NewReader("test"))
	req.Header.Set("X-Slug", "mycode")
	req.Host = "p.test"
	w := httptest.NewRecorder()
	h.CreatePaste(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if !h.store.Exists("mycode", storage.ScopePublic) {
		t.Error("paste with custom slug not saved")
	}
}

func TestCreatePasteConflict(t *testing.T) {
	h := newTestHandler(t)
	// First create
	req1 := httptest.NewRequest("POST", "/api/paste", strings.NewReader("v1"))
	req1.Header.Set("X-Slug", "dup")
	h.CreatePaste(httptest.NewRecorder(), req1)

	// Second create with same slug
	req2 := httptest.NewRequest("POST", "/api/paste", strings.NewReader("v2"))
	req2.Header.Set("X-Slug", "dup")
	w := httptest.NewRecorder()
	h.CreatePaste(w, req2)

	if w.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d", w.Code, http.StatusConflict)
	}
}

func TestCreatePrivatePasteNoAuth(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("POST", "/api/paste", strings.NewReader("secret"))
	req.Header.Set("X-Private", "true")
	w := httptest.NewRecorder()
	h.CreatePaste(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestGetPublicPasteRaw(t *testing.T) {
	h := newTestHandler(t)
	// Create a paste
	createReq := httptest.NewRequest("POST", "/api/paste", strings.NewReader("hello world"))
	createReq.Header.Set("X-Slug", "rawtest")
	h.CreatePaste(httptest.NewRecorder(), createReq)

	// Get raw
	req := httptest.NewRequest("GET", "/rawtest?raw=1", nil)
	req.SetPathValue("slug", "rawtest")
	w := httptest.NewRecorder()
	h.GetPublicPaste(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Body.String() != "hello world" {
		t.Errorf("body = %q, want %q", w.Body.String(), "hello world")
	}
	if w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("content-type = %q", w.Header().Get("Content-Type"))
	}
}

func TestGetPublicPasteBrowser(t *testing.T) {
	h := newTestHandler(t)
	createReq := httptest.NewRequest("POST", "/api/paste", strings.NewReader("package main"))
	createReq.Header.Set("X-Slug", "htmltest")
	h.CreatePaste(httptest.NewRecorder(), createReq)

	req := httptest.NewRequest("GET", "/htmltest", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.SetPathValue("slug", "htmltest")
	w := httptest.NewRecorder()
	h.GetPublicPaste(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "<html") {
		t.Error("expected HTML response for browser")
	}
}

func TestGetPublicPasteNotFound(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("GET", "/nonexistent", nil)
	req.SetPathValue("slug", "nonexistent")
	w := httptest.NewRecorder()
	h.GetPublicPaste(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestOverwritePaste(t *testing.T) {
	h := newTestHandler(t)
	// Create
	createReq := httptest.NewRequest("POST", "/api/paste", strings.NewReader("old"))
	createReq.Header.Set("X-Slug", "ow")
	h.CreatePaste(httptest.NewRecorder(), createReq)

	// Overwrite
	req := httptest.NewRequest("PUT", "/api/paste/ow", strings.NewReader("new content"))
	req.SetPathValue("slug", "ow")
	w := httptest.NewRecorder()
	h.OverwritePaste(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	// Verify content
	getReq := httptest.NewRequest("GET", "/ow?raw=1", nil)
	getReq.SetPathValue("slug", "ow")
	getW := httptest.NewRecorder()
	h.GetPublicPaste(getW, getReq)

	if getW.Body.String() != "new content" {
		t.Errorf("content = %q, want %q", getW.Body.String(), "new content")
	}
}

func TestLandingPage(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	h.LandingPage(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "<html") {
		t.Error("expected HTML landing page")
	}
	if strings.Contains(w.Body.String(), "__HOST__") {
		t.Error("expected __HOST__ placeholder to be replaced")
	}
	if !strings.Contains(w.Body.String(), "http://example.com/api/paste") {
		t.Error("expected curl example with request host")
	}
	if !strings.Contains(w.Body.String(), `id="drop"`) {
		t.Error("expected drop zone on landing page")
	}
	if !strings.Contains(w.Body.String(), landingJS) {
		t.Error("expected upload script to be injected")
	}
	sum := sha256.Sum256([]byte(landingJS))
	want := "script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, want) {
		t.Errorf("CSP %q does not pin the landing script hash", csp)
	}
}

func TestPrivatePasteAuth(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		DataDir:      dir,
		MaxPasteSize: 10 * 1024 * 1024,
		PrivateUser:  "admin",
		PrivatePass:  "secret",
	}
	store, _ := storage.NewStore(cfg)
	h := NewHandler(cfg, store)

	// Create private paste (requires auth)
	createReq := httptest.NewRequest("POST", "/api/paste", strings.NewReader("private data"))
	createReq.Header.Set("X-Slug", "priv")
	createReq.Header.Set("X-Private", "true")
	createReq.SetBasicAuth("admin", "secret")
	h.CreatePaste(httptest.NewRecorder(), createReq)

	// Get without auth -> 401
	req := httptest.NewRequest("GET", "/private/priv", nil)
	req.SetPathValue("slug", "priv")
	w := httptest.NewRecorder()
	h.AuthMiddleware(h.GetPrivatePaste)(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("no-auth status = %d, want %d", w.Code, http.StatusUnauthorized)
	}

	// Get with auth -> 200
	req2 := httptest.NewRequest("GET", "/private/priv", nil)
	req2.SetBasicAuth("admin", "secret")
	req2.SetPathValue("slug", "priv")
	w2 := httptest.NewRecorder()
	h.AuthMiddleware(h.GetPrivatePaste)(w2, req2)
	if w2.Code != http.StatusOK {
		t.Errorf("auth status = %d, want %d", w2.Code, http.StatusOK)
	}
	if w2.Body.String() != "private data" {
		t.Errorf("body = %q", w2.Body.String())
	}
}

func newAuthTestHandler(t *testing.T) *Handler {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{
		DataDir:      dir,
		MaxPasteSize: 10 * 1024 * 1024,
		PrivateUser:  "admin",
		PrivatePass:  "secret",
	}
	store, err := storage.NewStore(cfg)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return NewHandler(cfg, store)
}

func TestListPastes(t *testing.T) {
	h := newAuthTestHandler(t)
	// Public paste
	pubReq := httptest.NewRequest("POST", "/api/paste", strings.NewReader("pub"))
	pubReq.Header.Set("X-Slug", "pub")
	h.CreatePaste(httptest.NewRecorder(), pubReq)
	// Private paste
	privReq := httptest.NewRequest("POST", "/api/paste", strings.NewReader("priv"))
	privReq.Header.Set("X-Slug", "priv")
	privReq.Header.Set("X-Private", "true")
	privReq.SetBasicAuth("admin", "secret")
	h.CreatePaste(httptest.NewRecorder(), privReq)

	req := httptest.NewRequest("GET", "/api/pastes", nil)
	req.SetBasicAuth("admin", "secret")
	w := httptest.NewRecorder()
	h.ListPastes(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var body struct {
		Public  []models.Paste `json:"public"`
		Private []models.Paste `json:"private"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Public) != 1 || body.Public[0].Slug != "pub" {
		t.Errorf("public = %+v", body.Public)
	}
	if len(body.Private) != 1 || body.Private[0].Slug != "priv" {
		t.Errorf("private = %+v", body.Private)
	}
}

func TestListPastesNoAuth(t *testing.T) {
	h := newAuthTestHandler(t)
	req := httptest.NewRequest("GET", "/api/pastes", nil)
	w := httptest.NewRecorder()
	h.ListPastes(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestListPastesAuthNotConfigured(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("GET", "/api/pastes", nil)
	req.SetBasicAuth("admin", "secret")
	w := httptest.NewRecorder()
	h.ListPastes(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", w.Code, http.StatusForbidden)
	}
}

func TestDeletePaste(t *testing.T) {
	h := newAuthTestHandler(t)
	createReq := httptest.NewRequest("POST", "/api/paste", strings.NewReader("data"))
	createReq.Header.Set("X-Slug", "del")
	h.CreatePaste(httptest.NewRecorder(), createReq)

	req := httptest.NewRequest("DELETE", "/api/paste/del", nil)
	req.SetPathValue("slug", "del")
	req.SetBasicAuth("admin", "secret")
	w := httptest.NewRecorder()
	h.DeletePaste(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if h.store.Exists("del", storage.ScopePublic) {
		t.Error("paste still exists after delete")
	}
}

func TestDeletePastePrivate(t *testing.T) {
	h := newAuthTestHandler(t)
	createReq := httptest.NewRequest("POST", "/api/paste", strings.NewReader("secret"))
	createReq.Header.Set("X-Slug", "pdel")
	createReq.Header.Set("X-Private", "true")
	createReq.SetBasicAuth("admin", "secret")
	h.CreatePaste(httptest.NewRecorder(), createReq)

	req := httptest.NewRequest("DELETE", "/api/paste/pdel", nil)
	req.SetPathValue("slug", "pdel")
	req.Header.Set("X-Private", "true")
	req.SetBasicAuth("admin", "secret")
	w := httptest.NewRecorder()
	h.DeletePaste(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if h.store.Exists("pdel", storage.ScopePrivate) {
		t.Error("private paste still exists after delete")
	}
}

func TestDeletePasteNoAuth(t *testing.T) {
	h := newAuthTestHandler(t)
	req := httptest.NewRequest("DELETE", "/api/paste/x", nil)
	req.SetPathValue("slug", "x")
	w := httptest.NewRecorder()
	h.DeletePaste(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestDeletePasteNotFound(t *testing.T) {
	h := newAuthTestHandler(t)
	req := httptest.NewRequest("DELETE", "/api/paste/missing", nil)
	req.SetPathValue("slug", "missing")
	req.SetBasicAuth("admin", "secret")
	w := httptest.NewRecorder()
	h.DeletePaste(w, req)
	// Idempotent delete: missing paste is still 200.
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d (idempotent)", w.Code, http.StatusOK)
	}
}

func TestImagePasteServing(t *testing.T) {
	h := newTestHandler(t)
	// Minimal PNG: 8-byte signature + IHDR chunk header is enough for sniffing.
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)
	req := httptest.NewRequest("POST", "/api/paste", bytes.NewReader(png))
	req.Header.Set("X-Slug", "pic.png")
	req.Host = "paste.example.com"
	w := httptest.NewRecorder()
	h.CreatePaste(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d", w.Code)
	}

	// Raw serving must use the detected image type, not text/plain.
	req = httptest.NewRequest("GET", "/pic.png?raw=1", nil)
	req.SetPathValue("slug", "pic.png")
	w = httptest.NewRecorder()
	h.GetPublicPaste(w, req)
	if ct := w.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("raw content-type = %q, want image/png", ct)
	}

	// Browser view renders an inline image instead of a pre block.
	req = httptest.NewRequest("GET", "/pic.png", nil)
	req.SetPathValue("slug", "pic.png")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	w = httptest.NewRecorder()
	h.GetPublicPaste(w, req)
	if !strings.Contains(w.Body.String(), `<img class="paste-img"`) {
		t.Error("expected inline image in browser view")
	}
}

func TestTTLPaste(t *testing.T) {
	h := newTestHandler(t)

	req := httptest.NewRequest("POST", "/api/paste", strings.NewReader("fleeting"))
	req.Header.Set("X-Slug", "fleeting")
	req.Header.Set("X-TTL", "1ms")
	w := httptest.NewRecorder()
	h.CreatePaste(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d", w.Code)
	}

	time.Sleep(10 * time.Millisecond)

	req = httptest.NewRequest("GET", "/fleeting", nil)
	req.SetPathValue("slug", "fleeting")
	w = httptest.NewRecorder()
	h.GetPublicPaste(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expired paste status = %d, want 404", w.Code)
	}

	// Before expiry the paste must be reachable, proving the 404 is from TTL.
	h2 := newTestHandler(t)
	req = httptest.NewRequest("POST", "/api/paste", strings.NewReader("fleeting"))
	req.Header.Set("X-Slug", "fresh")
	req.Header.Set("X-TTL", "1h")
	w = httptest.NewRecorder()
	h2.CreatePaste(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d", w.Code)
	}
	req = httptest.NewRequest("GET", "/fresh", nil)
	req.SetPathValue("slug", "fresh")
	w = httptest.NewRecorder()
	h2.GetPublicPaste(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("unexpired paste status = %d, want 200", w.Code)
	}
}

func TestInvalidTTL(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest("POST", "/api/paste", strings.NewReader("x"))
	req.Header.Set("X-TTL", "soon")
	w := httptest.NewRecorder()
	h.CreatePaste(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestStorageLimitExceeded(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{DataDir: dir, MaxPasteSize: 1024, StorageLimit: 8}
	store, _ := storage.NewStore(cfg)
	h := NewHandler(cfg, store)

	req := httptest.NewRequest("POST", "/api/paste", strings.NewReader("too big for the quota"))
	w := httptest.NewRecorder()
	h.CreatePaste(w, req)
	if w.Code != http.StatusInsufficientStorage {
		t.Errorf("status = %d, want 507", w.Code)
	}
}

func TestLandingPageStorageWarning(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{DataDir: dir, MaxPasteSize: 1024, StorageLimit: 10}
	store, _ := storage.NewStore(cfg)
	h := NewHandler(cfg, store)

	// 9 of 10 bytes used crosses the 90% threshold.
	req := httptest.NewRequest("POST", "/api/paste", strings.NewReader("123456789"))
	w := httptest.NewRecorder()
	h.CreatePaste(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d", w.Code)
	}

	req = httptest.NewRequest("GET", "/", nil)
	w = httptest.NewRecorder()
	h.LandingPage(w, req)
	if !strings.Contains(w.Body.String(), "storage is 90% full") {
		t.Error("expected storage warning banner on landing page")
	}
}
