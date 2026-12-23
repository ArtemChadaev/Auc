package pay

import (
	"bytes"
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/apperr"
)

type TxManager interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) (err error)
}

type Service struct {
	txManager TxManager
	repo      *Repo
}

func NewService(txManager TxManager, repo *Repo) *Service {
	return &Service{
		txManager: txManager,
		repo:      repo,
	}
}

func (s *Service) changeBalance(ctx context.Context, uid uuid.UUID, changeBalance int) error {
	if _, err := s.repo.changeBalance(ctx, uid, changeBalance); err != nil {
		return fmt.Errorf("userService.changeBalance: %w", err)
	}
	return nil
}

// claimFreeCoin начисляет 1000 бесплатных монет пользователю не чаще одного раза в день.
// Лимит сбрасывается ежедневно в 00:00:00 UTC с сохранением состояния в Redis/Valkey.
func (s *Service) claimFreeCoin(ctx context.Context, uid uuid.UUID) (User, error) {
	now := time.Now().UTC()
	dateStr := now.Format("2006-01-02")
	redisKey := fmt.Sprintf("freecoin:user:%s:%s", uid.String(), dateStr)

	// Время до следующего 00:00:00 UTC
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	ttl := time.Until(midnight)
	if ttl <= 0 {
		ttl = time.Second
	}

	if s.valkey != nil && s.valkey.Raw() != nil {
		ok, err := s.valkey.Raw().SetNX(ctx, redisKey, "1", ttl).Result()
		if err != nil {
			return User{}, fmt.Errorf("userService.claimFreeCoin: check limit in redis: %w", apperr.NewAppError(err, 4))
		}
		if !ok {
			return User{}, errFreeCoinLimitReached
		}
	}

	var newBalance int
	if s.pool != nil {
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			if s.valkey != nil && s.valkey.Raw() != nil {
				delCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = s.valkey.Raw().Del(delCtx, redisKey).Err()
			}
			return User{}, fmt.Errorf("userService.claimFreeCoin: %w", err)
		}
		defer func() {
			_ = tx.Rollback(ctx)
		}()
		txRepo := s.repo.WithTx(tx)

		newBalance, err = txRepo.changeBalance(ctx, uid, 1000)
		if err != nil {
			if s.valkey != nil && s.valkey.Raw() != nil {
				delCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = s.valkey.Raw().Del(delCtx, redisKey).Err()
			}
			return User{}, fmt.Errorf("userService.claimFreeCoin: %w", err)
		}

		if err = txRepo.createLedgerEntry(ctx, uid, 1000, newBalance, "top_up", nil); err != nil {
			if s.valkey != nil && s.valkey.Raw() != nil {
				delCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = s.valkey.Raw().Del(delCtx, redisKey).Err()
			}
			return User{}, fmt.Errorf("userService.claimFreeCoin.createLedgerEntry: %w", err)
		}

		if err = tx.Commit(ctx); err != nil {
			if s.valkey != nil && s.valkey.Raw() != nil {
				delCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = s.valkey.Raw().Del(delCtx, redisKey).Err()
			}
			return User{}, fmt.Errorf("userService.claimFreeCoin: %w", err)
		}
	} else {
		var err error
		newBalance, err = s.repo.changeBalance(ctx, uid, 1000)
		if err != nil {
			if s.valkey != nil && s.valkey.Raw() != nil {
				delCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = s.valkey.Raw().Del(delCtx, redisKey).Err()
			}
			return User{}, fmt.Errorf("userService.claimFreeCoin: %w", err)
		}
		if err = s.repo.createLedgerEntry(ctx, uid, 1000, newBalance, "top_up", nil); err != nil {
			return User{}, fmt.Errorf("userService.claimFreeCoin.createLedgerEntry: %w", err)
		}
	}

	user, err := s.getUser(ctx, uid)
	if err != nil {
		return User{}, fmt.Errorf("userService.claimFreeCoin: %w", err)
	}

	return user, nil
}

func (s *Service) getTransactions(ctx context.Context, uid uuid.UUID) ([]ledgerEntry, error) {
	return s.repo.getLedgerEntries(ctx, uid)
}

// AdminTransferFunds переводит средства между пользователями с защитой от deadlock (сортировка по UUID) и записью в журнал.
func (s *Service) AdminTransferFunds(ctx context.Context, fromUID, toUID uuid.UUID, amount int) error {
	if fromUID == toUID {
		return fmt.Errorf("userService.AdminTransferFunds: %w", errSameUser)
	}
	if amount <= 0 {
		return fmt.Errorf("userService.AdminTransferFunds: %w", errInvalidAmount)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("userService.AdminTransferFunds.begin: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	txRepo := s.repo.WithTx(tx)

	// Сортировка по UUID для исключения deadlock при одновременных переводах
	firstUID, secondUID := fromUID, toUID
	if bytes.Compare(firstUID[:], secondUID[:]) > 0 {
		firstUID, secondUID = secondUID, firstUID
	}

	u1, err := txRepo.getUserForUpdate(ctx, firstUID)
	if err != nil {
		return fmt.Errorf("userService.AdminTransferFunds.getUserForUpdate u1: %w", err)
	}
	u2, err := txRepo.getUserForUpdate(ctx, secondUID)
	if err != nil {
		return fmt.Errorf("userService.AdminTransferFunds.getUserForUpdate u2: %w", err)
	}

	var fromUser User
	if u1.ID == fromUID {
		fromUser = u1
	} else {
		fromUser = u2
	}

	if fromUser.Balance-fromUser.Hold < amount {
		return fmt.Errorf("userService.AdminTransferFunds: %w", errInsufficientBalance)
	}

	fromNewBalance, err := txRepo.changeBalance(ctx, fromUID, -amount)
	if err != nil {
		return fmt.Errorf("userService.AdminTransferFunds.changeBalance sender: %w", err)
	}
	if err = txRepo.createLedgerEntry(ctx, fromUID, -amount, fromNewBalance, "transfer_to_seller", nil); err != nil {
		return fmt.Errorf("userService.AdminTransferFunds.createLedgerEntry sender: %w", err)
	}

	toNewBalance, err := txRepo.changeBalance(ctx, toUID, amount)
	if err != nil {
		return fmt.Errorf("userService.AdminTransferFunds.changeBalance recipient: %w", err)
	}
	if err = txRepo.createLedgerEntry(ctx, toUID, amount, toNewBalance, "payout_of_winnings", nil); err != nil {
		return fmt.Errorf("userService.AdminTransferFunds.createLedgerEntry recipient: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("userService.AdminTransferFunds.commit: %w", err)
	}
	return nil
}

// AdminChangeBalance начисляет или списывает средства пользователю администратором с созданием записи в журнале.
func (s *Service) AdminChangeBalance(ctx context.Context, targetUID uuid.UUID, amount int) (int, error) {
	if amount == 0 {
		return 0, fmt.Errorf("userService.AdminChangeBalance: %w", errInvalidAmount)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("userService.AdminChangeBalance.begin: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	txRepo := s.repo.WithTx(tx)

	targetUser, err := txRepo.getUserForUpdate(ctx, targetUID)
	if err != nil {
		return 0, fmt.Errorf("userService.AdminChangeBalance.getUserForUpdate: %w", err)
	}

	if amount < 0 && targetUser.Balance+amount < targetUser.Hold {
		return 0, fmt.Errorf("userService.AdminChangeBalance: %w", errInsufficientBalance)
	}

	newBalance, err := txRepo.changeBalance(ctx, targetUID, amount)
	if err != nil {
		return 0, fmt.Errorf("userService.AdminChangeBalance.changeBalance: %w", err)
	}

	entryType := "top_up"
	if amount < 0 {
		entryType = "transfer_to_seller"
	}

	if err = txRepo.createLedgerEntry(ctx, targetUID, amount, newBalance, entryType, nil); err != nil {
		return 0, fmt.Errorf("userService.AdminChangeBalance.createLedgerEntry: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("userService.AdminChangeBalance.commit: %w", err)
	}
	return newBalance, nil
}
