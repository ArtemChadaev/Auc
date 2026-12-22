package lot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/ArtemChadaev/Auction/internal/addon/storageS3"
	"github.com/ArtemChadaev/Auction/internal/addon/valkey"
	"github.com/ArtemChadaev/Auction/internal/user"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	repo     *Repo
	pool     *pgxpool.Pool
	photosS3 *storageS3.Client
	valkey   *valkey.Client
}

func NewService(repo *Repo, pool *pgxpool.Pool, photosS3 *storageS3.Client, valkey *valkey.Client) *Service {
	return &Service{repo: repo, pool: pool, photosS3: photosS3, valkey: valkey}
}

func (s *Service) list(ctx context.Context) ([]lot, error) {
	lots, err := s.repo.list(ctx)
	if err != nil {
		return nil, fmt.Errorf("lotService.list: %w", err)
	}
	return lots, nil
}

func (s *Service) getByID(ctx context.Context, id int64) (lot, error) {
	if id <= 0 {
		return lot{}, fmt.Errorf("lotService.getByID: %w", errInvalidID)
	}
	l, err := s.repo.getByID(ctx, id)
	if err != nil {
		return lot{}, fmt.Errorf("lotService.getByID: %w", err)
	}
	return l, nil
}

func (s *Service) getMyLots(ctx context.Context, sellerID uuid.UUID) ([]lot, error) {
	lots, err := s.repo.getMy(ctx, sellerID)
	if err != nil {
		return nil, fmt.Errorf("lotService.getMyLots: %w", err)
	}
	return lots, nil
}

func sanitizePhotoUUIDs(desc *description) {
	if desc == nil {
		return
	}
	raw := desc.getImages()
	if len(raw) == 0 {
		desc.Images = nil
		desc.PhotoURL = nil
		return
	}
	var arrImages [10]string
	var arrPhotos [10]string
	count := 0
	for _, p := range raw {
		if u, ok := extractUUID(p); ok {
			if count < 10 {
				arrImages[count] = u
				arrPhotos[count] = fmt.Sprintf("%s/%s", publicPhotosBucket, u)
				count++
			}
		}
	}
	if count > 0 {
		desc.Images = &arrImages
		desc.PhotoURL = &arrPhotos
	} else {
		desc.Images = nil
		desc.PhotoURL = nil
	}
}

func (s *Service) markPhotosAttached(ctx context.Context, desc description) {
	if s.valkey == nil || s.valkey.Raw() == nil {
		return
	}
	photos := desc.getImages()
	if len(photos) == 0 {
		return
	}
	var members []any
	for _, p := range photos {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if idx := strings.LastIndex(p, "/"); idx != -1 {
			p = p[idx+1:]
		}
		p = strings.TrimSpace(p)
		if p != "" {
			members = append(members, p)
		}
	}
	if len(members) > 0 {
		_ = s.valkey.Raw().ZRem(ctx, "photos:unattached", members...).Err()
	}
}

func (s *Service) createLot(ctx context.Context, sellerID uuid.UUID, req reqNewLot) (lot, error) {
	sanitizePhotoUUIDs(&req.Description)
	l, err := s.repo.create(
		ctx,
		sellerID,
		req.ItemID,
		req.Status,
		req.StartAmount,
		req.MinStep,
		req.Title,
		req.Description,
		req.StartedAt,
		req.EndedAt,
	)
	if err != nil {
		return lot{}, fmt.Errorf("lotService.createLot: %w", err)
	}
	s.markPhotosAttached(ctx, req.Description)
	return l, nil
}

func (s *Service) updateLot(ctx context.Context, id int64, sellerID uuid.UUID, req reqNewLot) (lot, error) {
	if id <= 0 {
		return lot{}, fmt.Errorf("lotService.updateLot: %w", errInvalidID)
	}
	sanitizePhotoUUIDs(&req.Description)
	l, err := s.repo.updateFromSeller(
		ctx,
		id,
		sellerID,
		req.ItemID,
		req.Status,
		req.StartAmount,
		req.MinStep,
		req.Title,
		req.Description,
		req.StartedAt,
		req.EndedAt,
	)
	if err != nil {
		return lot{}, fmt.Errorf("lotService.updateLot: %w", err)
	}
	s.markPhotosAttached(ctx, req.Description)
	return l, nil
}

func (s *Service) cancelLot(ctx context.Context, id int64, sellerID uuid.UUID) error {
	if id <= 0 {
		return fmt.Errorf("lotService.cancelLot: %w", errInvalidID)
	}
	if s.pool != nil {
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("lotService.cancelLot: %w", err)
		}
		defer func() {
			_ = tx.Rollback(ctx)
		}()
		txRepo := s.repo.WithTx(tx)

		lot, err := txRepo.getLotForCancel(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, storage.ErrNotFound) {
				return storage.ErrNotFound
			}
			return fmt.Errorf("lotService.cancelLot: %w", err)
		}

		if lot.SellerID != sellerID {
			return errForbidden
		}

		canCancel := false
		if lot.Status == draft || lot.Status == approved {
			canCancel = true
		} else if lot.Status == active && lot.StartedAt != nil && lot.StartedAt.After(time.Now().Add(time.Hour)) {
			canCancel = true
		}

		if !canCancel {
			return fmt.Errorf("lotService.cancelLot: cannot cancel lot in status %s: %w", lot.Status, storage.ErrNotFound)
		}

		bid, err := txRepo.getLastBid(ctx, id)
		if err != nil && !errors.Is(err, storage.ErrNotFound) && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lotService.cancelLot: %w", err)
		}
		if err == nil && bid.UserID != uuid.Nil() && bid.Amount > 0 {
			_, err = txRepo.getUserForUpdate(ctx, bid.UserID)
			if err != nil {
				return fmt.Errorf("lotService.cancelLot.getUserForUpdate: %w", err)
			}
			if err = txRepo.changeHold(ctx, bid.UserID, -bid.Amount); err != nil {
				return fmt.Errorf("lotService.cancelLot.changeHold: %w", err)
			}
		}

		if err = txRepo.setStatusCancelled(ctx, id); err != nil {
			return fmt.Errorf("lotService.cancelLot: %w", err)
		}

		if err = tx.Commit(ctx); err != nil {
			return fmt.Errorf("lotService.cancelLot: %w", err)
		}
		return nil
	}

	if err := s.repo.cancel(ctx, id, sellerID); err != nil {
		return fmt.Errorf("lotService.cancelLot: %w", err)
	}
	return nil
}

func (s *Service) adminCancelLot(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("lotService.AdminCancelLot: %w", errInvalidID)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("lotService.AdminCancelLot: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	txRepo := s.repo.WithTx(tx)

	lot, err := txRepo.getLotForCancel(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, storage.ErrNotFound) {
			return storage.ErrNotFound
		}
		return fmt.Errorf("lotService.AdminCancelLot: %w", err)
	}

	if lot.Status == finished || lot.Status == cancelled {
		return fmt.Errorf("lotService.AdminCancelLot: cannot cancel lot in status %s: %w", lot.Status, storage.ErrNotFound)
	}

	bid, err := txRepo.getLastBid(ctx, id)
	if err != nil && !errors.Is(err, storage.ErrNotFound) && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("lotService.AdminCancelLot: %w", err)
	}
	if err == nil && bid.UserID != uuid.Nil() && bid.Amount > 0 {
		_, err = txRepo.getUserForUpdate(ctx, bid.UserID)
		if err != nil {
			return fmt.Errorf("lotService.AdminCancelLot.getUserForUpdate: %w", err)
		}
		if err = txRepo.changeHold(ctx, bid.UserID, -bid.Amount); err != nil {
			return fmt.Errorf("lotService.AdminCancelLot.changeHold: %w", err)
		}
	}

	if err = txRepo.setStatusCancelled(ctx, id); err != nil {
		return fmt.Errorf("lotService.AdminCancelLot: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("lotService.AdminCancelLot: %w", err)
	}
	return nil
}

func (s *Service) activateLot(ctx context.Context, id int64, sellerID uuid.UUID, startedAt, endedAt *time.Time) (lot, error) {
	if id <= 0 {
		return lot{}, fmt.Errorf("lotService.activateLot: %w", errInvalidID)
	}
	if startedAt != nil && endedAt != nil && !endedAt.After(*startedAt) {
		return lot{}, fmt.Errorf("lotService.activateLot: %w", errInvalidReqBody)
	}
	l, err := s.repo.activate(ctx, id, sellerID, startedAt, endedAt)
	if err != nil {
		return lot{}, fmt.Errorf("lotService.activateLot: %w", err)
	}
	return l, nil
}

func (s *Service) approve(ctx context.Context, id int64) error {
	if err := s.repo.approve(ctx, id); err != nil {
		return fmt.Errorf("lotService.approve: %w", err)
	}
	return nil
}

func (s *Service) bid(ctx context.Context, idLot int64, uid uuid.UUID, amount int) error {
	// Первоначальная проверка и начало транзакции
	if amount <= 0 {
		return fmt.Errorf("lotService.bid: %w", errInvalidReqBody)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("lotService.bid: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	txRepo := s.repo.WithTx(tx)

	// Получение лота с for update (Другие ставки на этот лот ждут завершения)
	lot, err := txRepo.getByIDForUpdate(ctx, idLot)
	if err != nil {
		return fmt.Errorf("lotService.bid: %w", err)
	}
	if lot.SellerID == uid {
		return fmt.Errorf("lotService.bid: %w", errForbidden)
	}

	bid, err := txRepo.getLastBid(ctx, idLot)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return fmt.Errorf("lotService.bid: %w", err)
	}
	if err == nil && uid == bid.UserID {
		return fmt.Errorf("lotService.bid: %w", errLieder)
	}

	isFirst := errors.Is(err, storage.ErrNotFound)

	var currentUser user.User
	if isFirst {
		if amount < lot.StartAmount {
			return fmt.Errorf("lotService.bid: %w", errAmountSmall)
		}
		currentUser, err = txRepo.getUserForUpdate(ctx, uid)
		if err != nil {
			return fmt.Errorf("lotService.bid: %w", err)
		}
	} else {
		// У нас 2 пользователя чтобы не было deadlock всегда по порядку делаем select for update
		if amount < bid.Amount+lot.MinStep {
			return fmt.Errorf("lotService.bid: %w", errAmountSmall)
		}
		firstUID, secondUID := uid, bid.UserID
		if bytes.Compare(firstUID[:], secondUID[:]) > 0 {
			firstUID, secondUID = secondUID, firstUID
		}
		var u1, u2 user.User
		// 1. Блокируем первого по порядку
		u1, err = txRepo.getUserForUpdate(ctx, firstUID)
		if err != nil {
			return fmt.Errorf("lotService.bid: %w", err)
		}

		// 2. Блокируем второго по порядку
		u2, err = txRepo.getUserForUpdate(ctx, secondUID)
		if err != nil {
			return fmt.Errorf("lotService.bid: %w", err)
		}

		// Определяем, кто из них текущий пользователь, чтобы проверить баланс
		if u1.ID == uid {
			currentUser = u1
		} else {
			currentUser = u2
		}
	}

	if amount > currentUser.Balance-currentUser.Hold {
		return fmt.Errorf("lotService.bid: %w", errInsufficientBalance)
	}
	if err = txRepo.createBid(ctx, idLot, currentUser.ID, amount); err != nil {
		return fmt.Errorf("lotService.bid: %w", err)
	}
	if err = txRepo.changeHold(ctx, currentUser.ID, amount); err != nil {
		return fmt.Errorf("lotService.changeHold: %w", err)
	}

	if !isFirst {
		if err = txRepo.changeHold(ctx, bid.UserID, -bid.Amount); err != nil {
			return fmt.Errorf("lotService.changeHold: %w", err)
		}
	}

	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("lotService.bid: %w", err)
	}
	return nil
}

func (s *Service) getLotBids(ctx context.Context, idLot int64) ([]bid, error) {
	bids, err := s.repo.getLotBids(ctx, idLot)
	if err != nil {
		return nil, fmt.Errorf("lotService.getLotBids: %w", err)
	}
	return bids, nil
}
