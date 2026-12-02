package storage

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/semi710/nastebin/internal/config"
	"github.com/semi710/nastebin/internal/models"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{DataDir: dir}
	s, err := NewStore(cfg)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

func TestNewStoreCreatesDirs(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{DataDir: dir}
	_, err := NewStore(cfg)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	for _, sub := range []string{"public", "private", "metadata/public", "metadata/private"} {
		if _, err := os.Stat(filepath.Join(dir, sub)); err != nil {
			t.Errorf("dir %s not created: %v", sub, err)
		}
	}
}

func TestSaveAndGet(t *testing.T) {
	s := newTestStore(t)
	p := &models.Paste{Slug: "test", Private: false, Lang: "go"}
	if err := s.Save(p, strings.NewReader("hello world")); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if !s.Exists("test", ScopePublic) {
		t.Error("Exists returned false after Save")
	}

	meta, err := s.Get("test", ScopePublic)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if meta.Slug != "test" || meta.Size != 11 {
		t.Errorf("meta = %+v", meta)
	}

	rc, err := s.GetContent("test", ScopePublic)
	if err != nil {
		t.Fatalf("GetContent: %v", err)
	}
	defer func() { _ = rc.Close() }()
	data, _ := io.ReadAll(rc)
	if string(data) != "hello world" {
		t.Errorf("content = %q, want %q", data, "hello world")
	}
}

func TestSavePrivate(t *testing.T) {
	s := newTestStore(t)
	p := &models.Paste{Slug: "secret", Private: true}
	if err := s.Save(p, strings.NewReader("private data")); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := os.Stat(filepath.Join(s.cfg.DataDir, "public", "secret")); !os.IsNotExist(err) {
		t.Error("private paste found in public dir")
	}

	rc, err := s.GetContent("secret", ScopePrivate)
	if err != nil {
		t.Fatalf("GetContent private: %v", err)
	}
	defer func() { _ = rc.Close() }()
	data, _ := io.ReadAll(rc)
	if string(data) != "private data" {
		t.Errorf("content = %q", data)
	}
}

func TestOverwrite(t *testing.T) {
	s := newTestStore(t)
	p := &models.Paste{Slug: "ow", Private: false}
	if err := s.Save(p, strings.NewReader("old")); err != nil {
		t.Fatal(err)
	}

	if err := s.Overwrite("ow", strings.NewReader("new content"), ScopePublic, 0); err != nil {
		t.Fatalf("Overwrite: %v", err)
	}

	rc, _ := s.GetContent("ow", ScopePublic)
	defer func() { _ = rc.Close() }()
	data, _ := io.ReadAll(rc)
	if string(data) != "new content" {
		t.Errorf("content = %q, want 'new content'", data)
	}

	meta, _ := s.Get("ow", ScopePublic)
	if meta.Size != 11 {
		t.Errorf("size = %d, want 11", meta.Size)
	}
}

func TestExistsMissing(t *testing.T) {
	s := newTestStore(t)
	if s.Exists("nonexistent", ScopePublic) {
		t.Error("Exists returned true for missing slug")
	}
}

func TestValidateSlugRejectsTraversal(t *testing.T) {
	if err := validateSlug("../etc"); err == nil {
		t.Error("expected error for path traversal slug")
	}
	if err := validateSlug("foo/bar"); err == nil {
		t.Error("expected error for slash in slug")
	}
	if err := validateSlug("foo\\bar"); err == nil {
		t.Error("expected error for backslash in slug")
	}
}

func TestList(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save(&models.Paste{Slug: "a", Private: false}, strings.NewReader("a")); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(&models.Paste{Slug: "b", Private: false}, strings.NewReader("bb")); err != nil {
		t.Fatal(err)
	}

	pub, err := s.List(ScopePublic)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(pub) != 2 {
		t.Fatalf("public len = %d, want 2", len(pub))
	}

	priv, err := s.List(ScopePrivate)
	if err != nil {
		t.Fatalf("List private: %v", err)
	}
	if len(priv) != 0 {
		t.Errorf("private len = %d, want 0", len(priv))
	}
}

func TestDelete(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save(&models.Paste{Slug: "x", Private: false}, strings.NewReader("data")); err != nil {
		t.Fatal(err)
	}

	if err := s.Delete("x", ScopePublic); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if s.Exists("x", ScopePublic) {
		t.Error("paste still exists after delete")
	}

	// Idempotent: deleting a missing paste is not an error.
	if err := s.Delete("x", ScopePublic); err != nil {
		t.Errorf("idempotent delete: %v", err)
	}
}

func TestUniqueSlug(t *testing.T) {
	s := newTestStore(t)
	slug := s.UniqueSlug()
	if slug == "" {
		t.Error("UniqueSlug returned empty")
	}
	if s.Exists(slug, ScopePublic) || s.Exists(slug, ScopePrivate) {
		t.Error("UniqueSlug returned a slug that already exists")
	}
}

func TestSameSlugBothScopes(t *testing.T) {
	s := newTestStore(t)

	pub := &models.Paste{Slug: "shared", Private: false}
	if err := s.Save(pub, strings.NewReader("public content")); err != nil {
		t.Fatal(err)
	}

	priv := &models.Paste{Slug: "shared", Private: true}
	if err := s.Save(priv, strings.NewReader("private content")); err != nil {
		t.Fatal(err)
	}

	if !s.Exists("shared", ScopePublic) {
		t.Error("public scope missing")
	}
	if !s.Exists("shared", ScopePrivate) {
		t.Error("private scope missing")
	}

	pubMeta, _ := s.Get("shared", ScopePublic)
	if pubMeta.Private {
		t.Error("public metadata says private")
	}

	privMeta, _ := s.Get("shared", ScopePrivate)
	if !privMeta.Private {
		t.Error("private metadata says public")
	}

	pubContent, _ := s.GetContent("shared", ScopePublic)
	defer func() { _ = pubContent.Close() }()
	pubData, _ := io.ReadAll(pubContent)
	if string(pubData) != "public content" {
		t.Errorf("public content = %q", pubData)
	}

	privContent, _ := s.GetContent("shared", ScopePrivate)
	defer func() { _ = privContent.Close() }()
	privData, _ := io.ReadAll(privContent)
	if string(privData) != "private content" {
		t.Errorf("private content = %q", privData)
	}
}

func TestBurnDecrementDeletesAtZero(t *testing.T) {
	s := newTestStore(t)
	p := &models.Paste{Slug: "burn", Private: false, BurnCount: 2}
	if err := s.Save(p, strings.NewReader("burner content")); err != nil {
		t.Fatal(err)
	}

	if err := s.BurnDecrement("burn", ScopePublic); err != nil {
		t.Fatalf("first decrement: %v", err)
	}
	meta, _ := s.Get("burn", ScopePublic)
	if meta.BurnCount != 1 {
		t.Fatalf("after 1st decrement: BurnCount = %d, want 1", meta.BurnCount)
	}
	if !s.Exists("burn", ScopePublic) {
		t.Error("paste deleted before reaching 0")
	}

	if err := s.BurnDecrement("burn", ScopePublic); err != nil {
		t.Fatalf("second decrement: %v", err)
	}
	if s.Exists("burn", ScopePublic) {
		t.Error("paste still exists after burn count reached 0")
	}
}

func TestBurnDecrementNoOpOnNonBurner(t *testing.T) {
	s := newTestStore(t)
	p := &models.Paste{Slug: "normal", Private: false}
	if err := s.Save(p, strings.NewReader("normal content")); err != nil {
		t.Fatal(err)
	}

	if err := s.BurnDecrement("normal", ScopePublic); err != nil {
		t.Fatalf("decrement on non-burner: %v", err)
	}
	if !s.Exists("normal", ScopePublic) {
		t.Error("non-burner paste deleted by BurnDecrement")
	}
	meta, _ := s.Get("normal", ScopePublic)
	if meta.BurnCount != 0 {
		t.Errorf("BurnCount = %d, want 0", meta.BurnCount)
	}
}

func TestSweepExpired(t *testing.T) {
	s := newTestStore(t)
	expired := time.Now().Add(-1 * time.Minute)
	p := &models.Paste{Slug: "gone", ExpiresAt: &expired}
	if err := s.Save(p, strings.NewReader("bye")); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(&models.Paste{Slug: "stay"}, strings.NewReader("hi")); err != nil {
		t.Fatal(err)
	}

	s.sweepOnce()

	if s.Exists("gone", ScopePublic) {
		t.Error("expired paste not swept")
	}
	if !s.Exists("stay", ScopePublic) {
		t.Error("unexpired paste swept")
	}
}
