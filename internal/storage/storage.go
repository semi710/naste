package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/semi710/nastebin/internal/config"
	"github.com/semi710/nastebin/internal/models"
	"github.com/semi710/nastebin/internal/utils"
)

// ErrQuotaExceeded is returned when a paste alone is larger than the storage limit.
var ErrQuotaExceeded = errors.New("storage limit exceeded")

// Scope identifies whether a paste is public or private.
type Scope string

const (
	ScopePublic  Scope = "public"
	ScopePrivate Scope = "private"
)

// scopeFor converts a bool (from models.Paste.Private) to a Scope.
func scopeFor(private bool) Scope {
	if private {
		return ScopePrivate
	}
	return ScopePublic
}

// Store handles paste persistence on the local filesystem.
type Store struct {
	cfg *config.Config
	mu  sync.Mutex
}

// NewStore initializes a Store, ensuring required directories exist.
func NewStore(cfg *config.Config) (*Store, error) {
	s := &Store{cfg: cfg}
	for _, dir := range []string{
		string(ScopePublic),
		string(ScopePrivate),
		"metadata/" + string(ScopePublic),
		"metadata/" + string(ScopePrivate),
	} {
		path := filepath.Join(cfg.DataDir, dir)
		if err := os.MkdirAll(path, 0750); err != nil {
			return nil, fmt.Errorf("mkdir %s: %w", path, err)
		}
	}
	return s, nil
}

func (s *Store) contentPath(slug string, scope Scope) string {
	return filepath.Join(s.cfg.DataDir, string(scope), slug)
}

func (s *Store) metaPath(slug string, scope Scope) string {
	return filepath.Join(s.cfg.DataDir, "metadata", string(scope), slug+".json")
}

func (s *Store) metaDir(scope Scope) string {
	return filepath.Join(s.cfg.DataDir, "metadata", string(scope))
}

// validateSlug ensures a slug is safe to use in filesystem paths.
func validateSlug(slug string) error {
	if err := utils.Validate(slug); err != nil {
		return err
	}
	if strings.Contains(slug, "/") || strings.Contains(slug, "\\") || strings.Contains(slug, "..") {
		return &utils.InvalidSlugError{Reason: "chars", Message: "invalid slug"}
	}
	return nil
}

// Exists checks whether a paste with the given slug exists in the given scope.
func (s *Store) Exists(slug string, scope Scope) bool {
	if err := validateSlug(slug); err != nil {
		return false
	}
	_, err := os.Stat(s.contentPath(slug, scope))
	return err == nil
}

// Get retrieves a paste's metadata from the given scope.
func (s *Store) Get(slug string, scope Scope) (*models.Paste, error) {
	if err := validateSlug(slug); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(s.metaPath(slug, scope))
	if err != nil {
		return nil, fmt.Errorf("read metadata: %w", err)
	}
	var p models.Paste
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("decode metadata: %w", err)
	}
	return &p, nil
}

// GetContent returns the raw content reader for a paste.
func (s *Store) GetContent(slug string, scope Scope) (io.ReadCloser, error) {
	if err := validateSlug(slug); err != nil {
		return nil, err
	}
	f, err := os.Open(s.contentPath(slug, scope))
	if err != nil {
		return nil, fmt.Errorf("open paste: %w", err)
	}
	return f, nil
}

// writeContent writes data atomically to the scope directory and returns bytes written.
func (s *Store) writeContent(scope Scope, slug string, content io.Reader) (int64, error) {
	dir := filepath.Join(s.cfg.DataDir, string(scope))
	tmp, err := os.CreateTemp(dir, ".paste-*")
	if err != nil {
		return 0, fmt.Errorf("create temp: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	n, err := io.Copy(tmp, content)
	if closeErr := tmp.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, fmt.Errorf("write content: %w", err)
	}
	if err := os.Rename(tmpPath, s.contentPath(slug, scope)); err != nil {
		return 0, fmt.Errorf("rename: %w", err)
	}
	return n, nil
}

// writeMetadata writes metadata atomically to the paste's scope.
func (s *Store) writeMetadata(p *models.Paste) error {
	data, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encode metadata: %w", err)
	}
	scope := scopeFor(p.Private)
	tmp, err := os.CreateTemp(s.metaDir(scope), ".meta-*")
	if err != nil {
		return fmt.Errorf("create meta temp: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write metadata: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close meta temp: %w", err)
	}
	if err := os.Rename(tmpPath, s.metaPath(p.Slug, scope)); err != nil {
		return fmt.Errorf("rename metadata: %w", err)
	}
	return nil
}

// Save writes a new paste atomically. When a storage limit is configured and
// exceeded, oldest pastes are evicted to make room; if the new paste alone
// exceeds the limit it is removed again and ErrQuotaExceeded is returned.
func (s *Store) Save(p *models.Paste, content io.Reader) error {
	if err := validateSlug(p.Slug); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	scope := scopeFor(p.Private)
	n, err := s.writeContent(scope, p.Slug, content)
	if err != nil {
		return err
	}

	p.Size = n
	if err := s.writeMetadata(p); err != nil {
		return err
	}
	return s.enforceQuota(p.Slug, scope)
}

// Overwrite replaces an existing paste's content in the same scope. A positive
// ttl resets the expiry; zero keeps the existing one.
func (s *Store) Overwrite(slug string, content io.Reader, scope Scope, ttl time.Duration) error {
	if err := validateSlug(slug); err != nil {
		return err
	}

	p, err := s.Get(slug, scope)
	if err != nil {
		return fmt.Errorf("paste not found in %s scope: %w", scope, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	n, err := s.writeContent(scope, slug, content)
	if err != nil {
		return err
	}

	p.Size = n
	if ttl > 0 {
		t := time.Now().UTC().Add(ttl)
		p.ExpiresAt = &t
	}
	if err := s.writeMetadata(p); err != nil {
		return err
	}
	return s.enforceQuota(slug, scope)
}

// Usage returns the total size of all pastes in both scopes.
func (s *Store) Usage() (int64, error) {
	var total int64
	for _, scope := range []Scope{ScopePublic, ScopePrivate} {
		pastes, err := s.List(scope)
		if err != nil {
			return 0, err
		}
		for _, p := range pastes {
			total += p.Size
		}
	}
	return total, nil
}

// enforceQuota evicts oldest pastes (FIFO across both scopes, never the given
// one) until usage fits the configured limit. A paste larger than the whole
// limit can never fit and is rejected before anything is evicted.
func (s *Store) enforceQuota(slug string, scope Scope) error {
	if s.cfg.StorageLimit <= 0 {
		return nil
	}
	meta, err := s.Get(slug, scope)
	if err != nil {
		return err
	}
	if meta.Size > s.cfg.StorageLimit {
		if err := s.Delete(slug, scope); err != nil {
			return err
		}
		return ErrQuotaExceeded
	}
	usage, err := s.Usage()
	if err != nil || usage <= s.cfg.StorageLimit {
		return err
	}
	s.evictOldest(usage-s.cfg.StorageLimit, slug, scope)
	return nil
}

// evictOldest deletes oldest-first pastes until at least need bytes are freed.
// The paste identified by slug/scope is never evicted.
func (s *Store) evictOldest(need int64, slug string, scope Scope) {
	var all []models.Paste
	for _, sc := range []Scope{ScopePublic, ScopePrivate} {
		pastes, err := s.List(sc)
		if err != nil {
			log.Printf("evict: list %s: %v", sc, err)
			continue
		}
		all = append(all, pastes...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.Before(all[j].CreatedAt) })

	var freed int64
	for _, p := range all {
		if freed >= need {
			break
		}
		pScope := scopeFor(p.Private)
		if p.Slug == slug && pScope == scope {
			continue
		}
		if err := s.Delete(p.Slug, pScope); err != nil {
			log.Printf("evict: delete %s/%s: %v", pScope, p.Slug, err)
			continue
		}
		freed += p.Size
		log.Printf("evicted %s/%s (%d bytes) to stay under storage limit", pScope, p.Slug, p.Size)
	}
}

// SweepExpired periodically deletes pastes whose ExpiresAt has passed, until
// the context is cancelled.
func (s *Store) SweepExpired(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sweepOnce()
		}
	}
}

func (s *Store) sweepOnce() {
	for _, scope := range []Scope{ScopePublic, ScopePrivate} {
		pastes, err := s.List(scope)
		if err != nil {
			log.Printf("sweep: list %s: %v", scope, err)
			continue
		}
		for _, p := range pastes {
			if p.ExpiresAt == nil || p.ExpiresAt.After(time.Now()) {
				continue
			}
			if err := s.Delete(p.Slug, scope); err != nil {
				log.Printf("sweep: delete %s/%s: %v", scope, p.Slug, err)
				continue
			}
			log.Printf("swept expired %s/%s", scope, p.Slug)
		}
	}
}

// List returns metadata for all pastes in the given scope, sorted by slug.
func (s *Store) List(scope Scope) ([]models.Paste, error) {
	entries, err := os.ReadDir(s.metaDir(scope))
	if err != nil {
		return nil, fmt.Errorf("read metadata dir: %w", err)
	}
	pastes := []models.Paste{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.metaDir(scope), e.Name()))
		if err != nil {
			continue
		}
		var p models.Paste
		if err := json.Unmarshal(data, &p); err != nil {
			continue
		}
		pastes = append(pastes, p)
	}
	return pastes, nil
}

// Delete removes a paste's content and metadata from the given scope.
// Idempotent: returns nil if the paste does not exist.
func (s *Store) Delete(slug string, scope Scope) error {
	if err := validateSlug(slug); err != nil {
		return err
	}
	if err := os.Remove(s.contentPath(slug, scope)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove content: %w", err)
	}
	if err := os.Remove(s.metaPath(slug, scope)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove metadata: %w", err)
	}
	return nil
}

// BurnDecrement decrements the burn counter. If it reaches 0, the paste and
// its metadata are deleted. No-op if BurnCount is already 0 (not a burner).
func (s *Store) BurnDecrement(slug string, scope Scope) error {
	if err := validateSlug(slug); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	p, err := s.Get(slug, scope)
	if err != nil {
		return err
	}

	if p.BurnCount == 0 {
		return nil
	}

	p.BurnCount--

	if p.BurnCount == 0 {
		if err := os.Remove(s.contentPath(slug, scope)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove content: %w", err)
		}
		if err := os.Remove(s.metaPath(slug, scope)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove metadata: %w", err)
		}
		return nil
	}

	return s.writeMetadata(p)
}

// UniqueSlug generates a random slug that does not exist in either scope.
func (s *Store) UniqueSlug() string {
	for {
		slug := utils.Generate()
		if !s.Exists(slug, ScopePublic) && !s.Exists(slug, ScopePrivate) {
			return slug
		}
	}
}
