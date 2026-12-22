package documents

import (
	"context"
	"fmt"
	"strings"
	"uuid"
)

type repo interface {
	getActiveDocuments(ctx context.Context) ([]document, error)
	getDocumentByID(ctx context.Context, id int64) (document, error)
	getActiveDocumentByName(ctx context.Context, name string) (document, error)

	createConsent(ctx context.Context, docID int64, uid uuid.UUID) (userConsent, error)
	getUserConsents(ctx context.Context, uid uuid.UUID) ([]userConsent, error)
	getConsentByDocumentID(ctx context.Context, docID int64, uid uuid.UUID) (userConsent, error)
}

type Service struct {
	repo repo
}

func NewService(repo repo) *Service {
	return &Service{repo: repo}
}

func (s *Service) getActiveDocuments(ctx context.Context) ([]document, error) {
	docs, err := s.repo.getActiveDocuments(ctx)
	if err != nil {
		return nil, fmt.Errorf("documentService.GetActiveDocuments: %w", err)
	}
	return docs, nil
}

func (s *Service) getDocumentByID(ctx context.Context, id int64) (document, error) {
	if id <= 0 {
		return document{}, fmt.Errorf("documentService.GetDocumentByID: %w", errInvalidID)
	}
	doc, err := s.repo.getDocumentByID(ctx, id)
	if err != nil {
		return document{}, fmt.Errorf("documentService.GetDocumentByID: %w", err)
	}
	return doc, nil
}

func (s *Service) getActiveDocumentByName(ctx context.Context, name string) (document, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return document{}, fmt.Errorf("documentService.GetActiveDocumentByName: %w", errDocumentNotFound)
	}
	doc, err := s.repo.getActiveDocumentByName(ctx, trimmed)
	if err != nil {
		return document{}, fmt.Errorf("documentService.GetActiveDocumentByName: %w", err)
	}
	return doc, nil
}

func (s *Service) createConsent(ctx context.Context, uid uuid.UUID, docID int64) (userConsent, error) {
	if docID <= 0 {
		return userConsent{}, fmt.Errorf("documentService.CreateConsent: %w", errMissingDocumentID)
	}

	// Verify document exists
	if _, err := s.repo.getDocumentByID(ctx, docID); err != nil {
		return userConsent{}, fmt.Errorf("documentService.CreateConsent.checkDoc: %w", err)
	}

	consent, err := s.repo.createConsent(ctx, docID, uid)
	if err != nil {
		return userConsent{}, fmt.Errorf("documentService.CreateConsent: %w", err)
	}
	return consent, nil
}

func (s *Service) getUserConsents(ctx context.Context, uid uuid.UUID) ([]userConsent, error) {
	consents, err := s.repo.getUserConsents(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("documentService.GetUserConsents: %w", err)
	}
	return consents, nil
}

func (s *Service) getConsentByDocumentID(ctx context.Context, docID int64, uid uuid.UUID) (userConsent, error) {
	if docID <= 0 {
		return userConsent{}, fmt.Errorf("documentService.GetConsentByDocumentID: %w", errInvalidID)
	}
	consent, err := s.repo.getConsentByDocumentID(ctx, docID, uid)
	if err != nil {
		return userConsent{}, fmt.Errorf("documentService.GetConsentByDocumentID: %w", err)
	}
	return consent, nil
}
