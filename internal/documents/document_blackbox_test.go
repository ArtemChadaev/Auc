package documents

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/cfg"
	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testDBURL = "postgresql://test:password@localhost:5432/db"

func setupDocumentsTest(t *testing.T) (*Service, *pgxpool.Pool) {
	t.Helper()
	_ = cfg.Init()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, testDBURL)
	if err != nil {
		t.Fatalf("failed to connect to test postgres: %v", err)
	}

	repo := NewRepo(pool)
	service := NewService(repo)

	t.Cleanup(func() {
		pool.Close()
	})

	return service, pool
}

func createTestUser(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	uid := uuid.New()
	email := fmt.Sprintf("docuser_%s@example.com", strings.ReplaceAll(uid.String(), "-", ""))
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, name, email, password_hash)
		VALUES ($1, 'Doc User', $2, 'hash')
	`, uid, email)
	if err != nil {
		t.Fatalf("failed to insert test user: %v", err)
	}
	return uid
}

func createTestDocument(t *testing.T, pool *pgxpool.Pool, name, version string, isMajor bool, text string, supersededAt *time.Time) int64 {
	t.Helper()
	ctx := context.Background()
	var docID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO documents (name, version, is_major, text, superseded_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, name, version, isMajor, text, supersededAt).Scan(&docID)
	if err != nil {
		t.Fatalf("failed to insert test document: %v", err)
	}
	return docID
}

// -----------------------------------------------------------------------------
// 1. GetActiveDocuments
// -----------------------------------------------------------------------------
func TestGetActiveDocuments(t *testing.T) {
	service, pool := setupDocumentsTest(t)
	ctx := context.Background()

	uniqueTag := uuid.New().String()[:8]
	activeName := fmt.Sprintf("active-terms-%s", uniqueTag)
	supersededName := fmt.Sprintf("superseded-terms-%s", uniqueTag)

	activeDocID := createTestDocument(t, pool, activeName, "1.0", true, "Active doc text", nil)
	now := time.Now()
	supersededDocID := createTestDocument(t, pool, supersededName, "1.0", true, "Superseded doc text", &now)

	docs, err := service.GetActiveDocuments(ctx)
	if err != nil {
		t.Fatalf("GetActiveDocuments failed: %v", err)
	}

	var foundActive, foundSuperseded bool
	for _, doc := range docs {
		if doc.SupersededAt != nil {
			t.Errorf("GetActiveDocuments returned document %d with superseded_at != nil: %v", doc.ID, doc.SupersededAt)
		}
		if doc.ID == activeDocID {
			foundActive = true
		}
		if doc.ID == supersededDocID {
			foundSuperseded = true
		}
	}

	if !foundActive {
		t.Errorf("GetActiveDocuments did not include active document %d", activeDocID)
	}
	if foundSuperseded {
		t.Errorf("GetActiveDocuments unexpectedly included superseded document %d", supersededDocID)
	}
}

// -----------------------------------------------------------------------------
// 2. GetDocumentByID
// -----------------------------------------------------------------------------
func TestGetDocumentByID(t *testing.T) {
	service, pool := setupDocumentsTest(t)
	ctx := context.Background()

	docName := fmt.Sprintf("get-by-id-%s", uuid.New().String()[:8])
	docID := createTestDocument(t, pool, docName, "1.0", true, "Document by ID text", nil)

	// Valid ID -> returns doc
	doc, err := service.GetDocumentByID(ctx, docID)
	if err != nil {
		t.Fatalf("GetDocumentByID failed for valid ID: %v", err)
	}
	if doc.ID != docID {
		t.Errorf("expected doc ID %d, got %d", docID, doc.ID)
	}
	if doc.Name != docName {
		t.Errorf("expected doc Name %q, got %q", docName, doc.Name)
	}

	// Invalid ID (<= 0) -> returns error wrapping ErrInvalidID
	_, err = service.GetDocumentByID(ctx, 0)
	if err == nil {
		t.Errorf("GetDocumentByID(0) succeeded, expected ErrInvalidID")
	} else if !errors.Is(err, ErrInvalidID) {
		t.Errorf("GetDocumentByID(0) expected error wrapping ErrInvalidID, got: %v", err)
	}

	_, err = service.GetDocumentByID(ctx, -10)
	if err == nil {
		t.Errorf("GetDocumentByID(-10) succeeded, expected ErrInvalidID")
	} else if !errors.Is(err, ErrInvalidID) {
		t.Errorf("GetDocumentByID(-10) expected error wrapping ErrInvalidID, got: %v", err)
	}

	// Non-existent ID -> returns error wrapping storage.ErrNotFound
	_, err = service.GetDocumentByID(ctx, 999999999)
	if err == nil {
		t.Errorf("GetDocumentByID(nonExistent) succeeded, expected error")
	} else if !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("GetDocumentByID(nonExistent) expected storage.ErrNotFound, got: %v", err)
	}
}

// -----------------------------------------------------------------------------
// 3. GetActiveDocumentByName
// -----------------------------------------------------------------------------
func TestGetActiveDocumentByName(t *testing.T) {
	service, pool := setupDocumentsTest(t)
	ctx := context.Background()

	uniqueTag := uuid.New().String()[:8]
	activeName := fmt.Sprintf("active-name-%s", uniqueTag)
	supersededName := fmt.Sprintf("superseded-name-%s", uniqueTag)

	createTestDocument(t, pool, activeName, "1.0", true, "Active by name text", nil)
	now := time.Now()
	createTestDocument(t, pool, supersededName, "1.0", true, "Superseded by name text", &now)

	// Active doc name -> returns doc
	doc, err := service.GetActiveDocumentByName(ctx, activeName)
	if err != nil {
		t.Fatalf("GetActiveDocumentByName failed for active doc: %v", err)
	}
	if doc.Name != activeName {
		t.Errorf("expected doc Name %q, got %q", activeName, doc.Name)
	}
	if doc.SupersededAt != nil {
		t.Errorf("expected SupersededAt == nil for active doc, got %v", doc.SupersededAt)
	}

	// Superseded doc name -> returns error
	_, err = service.GetActiveDocumentByName(ctx, supersededName)
	if err == nil {
		t.Errorf("GetActiveDocumentByName succeeded for superseded doc, expected error")
	}

	// Empty/whitespace name -> returns error wrapping ErrDocumentNotFound
	_, err = service.GetActiveDocumentByName(ctx, "")
	if err == nil {
		t.Errorf("GetActiveDocumentByName(\"\") succeeded, expected ErrDocumentNotFound")
	} else if !errors.Is(err, ErrDocumentNotFound) {
		t.Errorf("GetActiveDocumentByName(\"\") expected ErrDocumentNotFound, got: %v", err)
	}

	_, err = service.GetActiveDocumentByName(ctx, "   ")
	if err == nil {
		t.Errorf("GetActiveDocumentByName(\"   \") succeeded, expected ErrDocumentNotFound")
	} else if !errors.Is(err, ErrDocumentNotFound) {
		t.Errorf("GetActiveDocumentByName(\"   \") expected ErrDocumentNotFound, got: %v", err)
	}
}

// -----------------------------------------------------------------------------
// 4. CreateConsent and GetConsents
// -----------------------------------------------------------------------------
func TestCreateConsent_And_GetConsents(t *testing.T) {
	service, pool := setupDocumentsTest(t)
	ctx := context.Background()

	uid := createTestUser(t, pool)
	docName := fmt.Sprintf("consent-doc-%s", uuid.New().String()[:8])
	docID := createTestDocument(t, pool, docName, "1.0", true, "Consent document text", nil)

	// service.CreateConsent(ctx, uid, docID) -> returns UserConsent
	consent, err := service.CreateConsent(ctx, uid, docID)
	if err != nil {
		t.Fatalf("CreateConsent failed: %v", err)
	}
	if consent.UserID != uid {
		t.Errorf("expected consent UserID %s, got %s", uid, consent.UserID)
	}
	if consent.DocumentID != docID {
		t.Errorf("expected consent DocumentID %d, got %d", docID, consent.DocumentID)
	}
	if consent.CreatedAt.IsZero() {
		t.Errorf("expected non-zero CreatedAt in returned UserConsent")
	}

	// Re-signing (CreateConsent again) -> succeeds and updates timestamp (idempotent / upsert)
	time.Sleep(10 * time.Millisecond)
	consent2, err := service.CreateConsent(ctx, uid, docID)
	if err != nil {
		t.Fatalf("re-signing CreateConsent failed: %v", err)
	}
	if consent2.DocumentID != docID || consent2.UserID != uid {
		t.Errorf("re-signing returned unexpected consent: %+v", consent2)
	}

	// Invalid docID (<= 0) -> returns error wrapping ErrMissingDocumentID
	_, err = service.CreateConsent(ctx, uid, 0)
	if err == nil {
		t.Errorf("CreateConsent(docID=0) succeeded, expected ErrMissingDocumentID")
	} else if !errors.Is(err, ErrMissingDocumentID) {
		t.Errorf("CreateConsent(docID=0) expected ErrMissingDocumentID, got: %v", err)
	}

	_, err = service.CreateConsent(ctx, uid, -1)
	if err == nil {
		t.Errorf("CreateConsent(docID=-1) succeeded, expected ErrMissingDocumentID")
	} else if !errors.Is(err, ErrMissingDocumentID) {
		t.Errorf("CreateConsent(docID=-1) expected ErrMissingDocumentID, got: %v", err)
	}

	// Non-existent docID -> returns error
	_, err = service.CreateConsent(ctx, uid, 999999999)
	if err == nil {
		t.Errorf("CreateConsent(nonExistentDocID) succeeded, expected error")
	}

	// Non-existent user -> returns error (foreign key violation)
	nonExistentUID := uuid.New()
	_, err = service.CreateConsent(ctx, nonExistentUID, docID)
	if err == nil {
		t.Errorf("CreateConsent(nonExistentUser) succeeded, expected error")
	}

	// service.GetUserConsents(ctx, uid) -> returns list containing the consent
	consents, err := service.GetUserConsents(ctx, uid)
	if err != nil {
		t.Fatalf("GetUserConsents failed: %v", err)
	}
	var foundConsent bool
	for _, c := range consents {
		if c.DocumentID == docID && c.UserID == uid {
			foundConsent = true
		}
	}
	if !foundConsent {
		t.Errorf("GetUserConsents did not return created consent: %+v", consents)
	}

	// service.GetConsentByDocumentID(ctx, docID, uid) -> returns the consent
	docConsent, err := service.GetConsentByDocumentID(ctx, docID, uid)
	if err != nil {
		t.Fatalf("GetConsentByDocumentID failed: %v", err)
	}
	if docConsent.DocumentID != docID || docConsent.UserID != uid {
		t.Errorf("GetConsentByDocumentID mismatch: expected (%d, %s), got (%d, %s)", docID, uid, docConsent.DocumentID, docConsent.UserID)
	}

	// service.GetConsentByDocumentID(ctx, docID, nonExistentUID) -> returns error
	_, err = service.GetConsentByDocumentID(ctx, docID, nonExistentUID)
	if err == nil {
		t.Errorf("GetConsentByDocumentID with non-existent user succeeded, expected error")
	}
}
