package handlers

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/semi710/nastebin/internal/config"
	"github.com/semi710/nastebin/internal/models"
	"github.com/semi710/nastebin/internal/storage"
	"github.com/semi710/nastebin/internal/utils"
)

// Handler holds dependencies for all HTTP handlers.
type Handler struct {
	cfg   *config.Config
	store *storage.Store
}

func NewHandler(cfg *config.Config, store *storage.Store) *Handler {
	return &Handler{cfg: cfg, store: store}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", h.HealthCheck)
	mux.HandleFunc("POST /api/paste", h.CreatePaste)
	mux.HandleFunc("PUT /api/paste/{slug}", h.OverwritePaste)
	mux.HandleFunc("DELETE /api/paste/{slug}", h.DeletePaste)
	mux.HandleFunc("GET /api/pastes", h.ListPastes)
	mux.HandleFunc("GET /private/{slug}", h.AuthMiddleware(h.GetPrivatePaste))
	mux.HandleFunc("GET /{slug}", h.GetPublicPaste)
	mux.HandleFunc("GET /", h.LandingPage)
}

func (h *Handler) HealthCheck(w http.ResponseWriter, _ *http.Request) {
	usage, err := h.store.Usage()
	if err != nil {
		log.Printf("usage: %v", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"storage_used":  usage,
		"storage_limit": h.cfg.StorageLimit,
	})
}

// schemeFrom detects the URL scheme from TLS state or X-Forwarded-Proto.
func schemeFrom(r *http.Request) string {
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		return proto
	}
	if r.TLS == nil {
		return "http"
	}
	return "https"
}

// pasteURL builds the public or private URL for a paste.
func pasteURL(r *http.Request, slug string, scope storage.Scope) string {
	scheme := schemeFrom(r)
	if scope == storage.ScopePrivate {
		return fmt.Sprintf("%s://%s/private/%s", scheme, r.Host, slug)
	}
	return fmt.Sprintf("%s://%s/%s", scheme, r.Host, slug)
}

// writeJSON writes a JSON response with the given status code.
func writeJSON[T any](w http.ResponseWriter, status int, data T) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// landingCSP pins the inline upload script by hash, so any drift fails closed
// in the browser instead of shipping a script-src 'unsafe-inline' escape hatch.
var landingCSP = func() string {
	sum := sha256.Sum256([]byte(landingJS))
	return "default-src 'none'; style-src 'unsafe-inline'; img-src data:; " +
		"script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) +
		"'; connect-src 'self'; frame-ancestors 'none'"
}()

// scopeFromRequest reads X-Private header and returns the scope.
func scopeFromRequest(r *http.Request) storage.Scope {
	if r.Header.Get("X-Private") == "true" {
		return storage.ScopePrivate
	}
	return storage.ScopePublic
}

// requirePrivateAuth checks server config and client creds for private scope.
// Returns true if the request should continue, false if it was rejected.
func (h *Handler) requirePrivateAuth(w http.ResponseWriter, r *http.Request) bool {
	if h.cfg.PrivateUser == "" || h.cfg.PrivatePass == "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "private_auth_not_configured"})
		return false
	}
	if !h.checkBasicAuth(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Private Paste"`)
		w.WriteHeader(http.StatusUnauthorized)
		return false
	}
	return true
}

func (h *Handler) CreatePaste(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxPasteSize)

	var slug string
	if s := r.Header.Get("X-Slug"); s != "" {
		slug = s
	} else {
		slug = h.store.UniqueSlug()
	}

	if err := utils.Validate(slug); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_slug"})
		return
	}

	scope := scopeFromRequest(r)

	if scope == storage.ScopePrivate && !h.requirePrivateAuth(w, r) {
		return
	}

	if h.store.Exists(slug, scope) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "slug_exists"})
		return
	}

	content, err := io.ReadAll(r.Body)
	if err != nil {
		if strings.Contains(err.Error(), "http: request body too large") {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		log.Printf("read body: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_ = r.Body.Close()

	paste := &models.Paste{
		Slug:      slug,
		Private:   scope == storage.ScopePrivate,
		Lang:      r.Header.Get("X-Lang"),
		CreatedAt: time.Now().UTC(),
	}

	if ttl := r.Header.Get("X-TTL"); ttl != "" {
		d, err := utils.ParseTTL(ttl)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_ttl"})
			return
		}
		t := time.Now().UTC().Add(d)
		paste.ExpiresAt = &t
	}

	if bc := r.Header.Get("X-Burner"); bc != "" {
		n, err := strconv.Atoi(bc)
		if err != nil || n < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_burner"})
			return
		}
		paste.BurnCount = n
	}

	if h.cfg.StorageLimit > 0 && int64(len(content)) > h.cfg.StorageLimit {
		writeJSON(w, http.StatusInsufficientStorage, map[string]string{"error": "storage_limit_exceeded"})
		return
	}

	if err := h.store.Save(paste, strings.NewReader(string(content))); err != nil {
		if errors.Is(err, storage.ErrQuotaExceeded) {
			writeJSON(w, http.StatusInsufficientStorage, map[string]string{"error": "storage_limit_exceeded"})
			return
		}
		log.Printf("save paste: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"url": pasteURL(r, slug, scope)})
}

func (h *Handler) OverwritePaste(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxPasteSize)

	slug := r.PathValue("slug")

	if err := utils.Validate(slug); err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	scope := scopeFromRequest(r)

	if scope == storage.ScopePrivate && !h.requirePrivateAuth(w, r) {
		return
	}

	if !h.store.Exists(slug, scope) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "slug_not_found_in_scope"})
		return
	}

	if meta, err := h.store.Get(slug, scope); err == nil && isExpired(meta) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "slug_not_found_in_scope"})
		return
	}

	content, err := io.ReadAll(r.Body)
	if err != nil {
		if strings.Contains(err.Error(), "http: request body too large") {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		log.Printf("read body: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_ = r.Body.Close()

	if h.cfg.StorageLimit > 0 && int64(len(content)) > h.cfg.StorageLimit {
		writeJSON(w, http.StatusInsufficientStorage, map[string]string{"error": "storage_limit_exceeded"})
		return
	}

	var ttl time.Duration
	if v := r.Header.Get("X-TTL"); v != "" {
		d, err := utils.ParseTTL(v)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_ttl"})
			return
		}
		ttl = d
	}

	if err := h.store.Overwrite(slug, strings.NewReader(string(content)), scope, ttl); err != nil {
		if errors.Is(err, storage.ErrQuotaExceeded) {
			writeJSON(w, http.StatusInsufficientStorage, map[string]string{"error": "storage_limit_exceeded"})
			return
		}
		log.Printf("overwrite paste: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "updated", "url": pasteURL(r, slug, scope)})
}

// ListPastes returns metadata for all public and private pastes. Requires admin auth.
func (h *Handler) ListPastes(w http.ResponseWriter, r *http.Request) {
	if !h.requirePrivateAuth(w, r) {
		return
	}
	pub, err := h.store.List(storage.ScopePublic)
	if err != nil {
		log.Printf("list public: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	priv, err := h.store.List(storage.ScopePrivate)
	if err != nil {
		log.Printf("list private: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"public":  pub,
		"private": priv,
	})
}

// DeletePaste removes a paste from the scope indicated by X-Private. Requires admin auth.
func (h *Handler) DeletePaste(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")

	if err := utils.Validate(slug); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_slug"})
		return
	}

	if !h.requirePrivateAuth(w, r) {
		return
	}

	scope := scopeFromRequest(r)

	if err := h.store.Delete(slug, scope); err != nil {
		log.Printf("delete paste: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handler) GetPublicPaste(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")

	if err := utils.Validate(slug); err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	meta, err := h.store.Get(slug, storage.ScopePublic)
	if err != nil || meta.Private || isExpired(meta) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	content, err := h.store.GetContent(slug, storage.ScopePublic)
	if err != nil {
		log.Printf("get content: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer func() { _ = content.Close() }()

	data, err := io.ReadAll(content)
	if err != nil {
		log.Printf("read content: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if meta.BurnCount > 0 {
		if err := h.store.BurnDecrement(slug, storage.ScopePublic); err != nil {
			log.Printf("burn decrement: %v", err)
		}
	}

	if r.URL.Query().Get("raw") == "1" || !isBrowser(r) {
		w.Header().Set("Content-Type", serveType(slug, data))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", pasteViewCSP)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(renderPasteView(slug, formatSize(meta.Size), viewContent(slug, data))))
}

func (h *Handler) GetPrivatePaste(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")

	if err := utils.Validate(slug); err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	meta, err := h.store.Get(slug, storage.ScopePrivate)
	if err != nil || isExpired(meta) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	content, err := h.store.GetContent(slug, storage.ScopePrivate)
	if err != nil {
		log.Printf("get content: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer func() { _ = content.Close() }()

	data, err := io.ReadAll(content)
	if err != nil {
		log.Printf("read content: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if meta.BurnCount > 0 {
		if err := h.store.BurnDecrement(slug, storage.ScopePrivate); err != nil {
			log.Printf("burn decrement: %v", err)
		}
	}

	if r.URL.Query().Get("raw") == "1" || !isBrowser(r) {
		w.Header().Set("Content-Type", serveType(slug, data))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", pasteViewCSP)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(renderPasteView(slug, formatSize(meta.Size), viewContent(slug, data))))
}

// pasteViewCSP allows the inlined image of binary pastes in addition to the
// data: favicon.
const pasteViewCSP = "default-src 'none'; style-src 'unsafe-inline'; img-src data: 'self'; frame-ancestors 'none'"

// renderPasteView fills the paste view template's placeholders.
func renderPasteView(slug, size, content string) string {
	page := strings.ReplaceAll(pasteViewHTML, "__SLUG__", slug)
	page = strings.ReplaceAll(page, "__SIZE__", size)
	return strings.ReplaceAll(page, "__CONTENT__", content)
}

// isExpired reports whether a paste's TTL has passed.
func isExpired(p *models.Paste) bool {
	return p.ExpiresAt != nil && p.ExpiresAt.Before(time.Now())
}

// serveType returns the content type for raw serving: the detected binary type
// for images and other blobs, text/plain for everything text-ish.
func serveType(slug string, data []byte) string {
	ct := detectContentType(slug, data)
	if isTextType(ct) {
		return "text/plain; charset=utf-8"
	}
	return ct
}

// detectContentType prefers the slug's file extension, falling back to magic
// byte sniffing.
func detectContentType(slug string, data []byte) string {
	if ct := mime.TypeByExtension(filepath.Ext(slug)); ct != "" {
		return ct
	}
	return http.DetectContentType(data)
}

func isTextType(ct string) bool {
	if strings.HasPrefix(ct, "text/") {
		return true
	}
	switch ct {
	case "application/json", "application/xml", "application/javascript",
		"application/yaml", "application/x-yaml", "application/toml":
		return true
	}
	return false
}

// viewContent builds the paste page body: highlighted text, an inline image,
// or a download hint for other binaries.
func viewContent(slug string, data []byte) string {
	ct := detectContentType(slug, data)
	if strings.HasPrefix(ct, "image/") {
		return fmt.Sprintf(`<img class="paste-img" src="?raw=1" alt="%s">`, slug)
	}
	if !isTextType(ct) {
		return fmt.Sprintf(`<p class="binary">binary paste (%s) - <a href="?raw=1" download="%s">download</a></p>`, ct, slug)
	}
	return fmt.Sprintf("<pre><code>%s</code></pre>", highlightSyntax(string(data)))
}

func (h *Handler) LandingPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The landing page needs inline style + script; allow them via a page-specific
	// CSP with a hash of the exact script bytes instead of weakening the global one.
	w.Header().Set("Content-Security-Policy", landingCSP)
	w.WriteHeader(http.StatusOK)
	host := schemeFrom(r) + "://" + r.Host
	page := strings.ReplaceAll(landingHTML, "__HOST__", host)
	page = strings.ReplaceAll(page, "__LANDING_JS__", landingJS)
	page = strings.ReplaceAll(page, "__STORAGE_WARNING__", h.storageWarning())
	_, _ = w.Write([]byte(page))
}

// storageWarning returns a banner when usage crosses 90% of the configured
// storage limit; empty when no limit is set or usage is below the threshold.
func (h *Handler) storageWarning() string {
	if h.cfg.StorageLimit <= 0 {
		return ""
	}
	usage, err := h.store.Usage()
	if err != nil || usage*10 < h.cfg.StorageLimit*9 {
		return ""
	}
	pct := usage * 100 / h.cfg.StorageLimit
	return fmt.Sprintf(
		`<div class="warn">storage is %d%% full - please reach out to the owner. new uploads will remove the oldest uploads until enough space is available.</div>`,
		pct)
}

func (h *Handler) AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.checkBasicAuth(r) {
			w.Header().Set("WWW-Authenticate", `Basic realm="Private Paste"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (h *Handler) checkBasicAuth(r *http.Request) bool {
	if h.cfg.PrivateUser == "" || h.cfg.PrivatePass == "" {
		return false
	}
	user, pass, ok := r.BasicAuth()
	if !ok {
		return false
	}
	userMatch := subtle.ConstantTimeCompare([]byte(user), []byte(h.cfg.PrivateUser)) == 1
	passMatch := subtle.ConstantTimeCompare([]byte(pass), []byte(h.cfg.PrivatePass)) == 1
	return userMatch && passMatch
}
