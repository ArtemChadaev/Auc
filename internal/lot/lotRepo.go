package lot

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/ArtemChadaev/Auction/internal/addon/storage"
	"github.com/ArtemChadaev/Auction/internal/user"
	"github.com/jackc/pgx/v5"
)

type Repo struct {
	db storage.DBTX
}

func NewRepo(db storage.DBTX) *Repo {
	return &Repo{db: db}
}

func (r *Repo) WithTx(tx storage.DBTX) *Repo {
	return &Repo{db: tx}
}

func (r *Repo) create(
	ctx context.Context,
	sellerID uuid.UUID,
	itemID int64,
	status Status,
	startAmount int64,
	minStep int64,
	title string,
	description Description,
	startedAt *time.Time,
	endedAt *time.Time,
) (Lot, error) {
	rows, err := r.db.Query(ctx, `
		INSERT INTO lots (seller_id, item_id, status, start_amount, min_step, title, description, started_at, ends_at) 
		SELECT $1, id, $3, $4, $5, $6, $7, $8, $9
		FROM items
		WHERE id = $2 AND owner_id = $1
		RETURNING *`,
		sellerID, itemID, status, startAmount, minStep, title, description, startedAt, endedAt,
	)
	if err != nil {
		return Lot{}, fmt.Errorf("lotRepo.create: %w", storage.ErrRepo(err))
	}
	lot, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Lot])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if res, _ := r.db.Exec(ctx, "SELECT 1 FROM items WHERE id = $1 AND owner_id = $2", itemID, sellerID); res.RowsAffected() == 0 {
				return Lot{}, fmt.Errorf("lotRepo.create: %w", storage.ErrForbidden)
			}
		}
		return Lot{}, fmt.Errorf("lotRepo.create: %w", storage.ErrRepo(err))
	}
	return lot, nil
}

func (r *Repo) updateFromSeller(
	ctx context.Context,
	id int64,
	sellerID uuid.UUID,
	itemID int64,
	status Status,
	startAmount int64,
	minStep int64,
	title string,
	description Description,
	startedAt *time.Time,
	endedAt *time.Time,
) (Lot, error) {
	rows, err := r.db.Query(ctx, `
		UPDATE lots 
		SET item_id = i.id, status = $4, start_amount = $5, min_step = $6, title = $7, description = $8, started_at = $9, ends_at = $10
		FROM items i
		WHERE lots.id = $1 AND lots.seller_id = $2 AND i.id = $3 AND i.owner_id = $2
		RETURNING lots.*`,
		id, sellerID, itemID, status, startAmount, minStep, title, description, startedAt, endedAt,
	)
	if err != nil {
		return Lot{}, fmt.Errorf("lotRepo.updateFromSeller: %w", storage.ErrRepo(err))
	}
	lot, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Lot])
	if err != nil {
		return Lot{}, fmt.Errorf("lotRepo.updateFromSeller: %w", storage.ErrRepo(err))
	}
	return lot, nil
}

func (r *Repo) activate(ctx context.Context, id int64, sellerID uuid.UUID, startedAt, endedAt *time.Time) (Lot, error) {
	rows, err := r.db.Query(ctx, `
		UPDATE lots 
		SET status = $1,
		    started_at = COALESCE($4, started_at, now()),
		    ends_at = COALESCE($5, ends_at)
		WHERE id = $2 AND seller_id = $3 AND status = $6
		RETURNING *`,
		Active, id, sellerID, startedAt, endedAt, Approved,
	)
	if err != nil {
		return Lot{}, fmt.Errorf("lotRepo.activate: %w", storage.ErrRepo(err))
	}
	lot, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[Lot])
	if err != nil {
		var currentStatus Status
		var currentSeller uuid.UUID
		checkErr := r.db.QueryRow(ctx, "SELECT status, seller_id FROM lots WHERE id = $1", id).Scan(&currentStatus, &currentSeller)
		if checkErr == nil {
			if currentSeller != sellerID {
				return Lot{}, fmt.Errorf("lotRepo.activate: %w", ErrForbidden)
			}
			if currentStatus != Approved {
				return Lot{}, fmt.Errorf("lotRepo.activate: %w", ErrLotNotApproved)
			}
		}
		return Lot{}, fmt.Errorf("lotRepo.activate: %w", storage.ErrRepo(err))
	}
	return lot, nil
}

func (r *Repo) updateAfterFinish(ctx context.Context, id int64, winnerID uuid.UUID, finishAmount int64) error {
	res, err := r.db.Exec(ctx, `
		UPDATE lots 
		SET winner_id = $1, finish_amount = $2
		WHERE id = $3`,
		winnerID, finishAmount, id,
	)
	if err != nil {
		return fmt.Errorf("lotRepo.updateAfterFinish: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("lotRepo.updateAfterFinish: %w", storage.ErrNotFound)
	}
	return nil
}

func (r *Repo) getById(ctx context.Context, id int64) (Lot, error) {
	var lot Lot
	row, err := r.db.Query(ctx, "SELECT * FROM lots WHERE id = $1", id)
	if err != nil {
		return lot, fmt.Errorf("lotRepo.getById: %w", storage.ErrRepo(err))
	}
	lot, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[Lot])
	if err != nil {
		return lot, fmt.Errorf("lotRepo.getById: %w", storage.ErrRepo(err))
	}
	return lot, nil
}

func (r *Repo) getMy(ctx context.Context, sellerID uuid.UUID) ([]Lot, error) {
	rows, err := r.db.Query(ctx, "SELECT * FROM lots WHERE seller_id = $1 ORDER BY id DESC", sellerID)
	if err != nil {
		return nil, fmt.Errorf("lotRepo.getMy: %w", storage.ErrRepo(err))
	}
	lots, err := pgx.CollectRows(rows, pgx.RowToStructByName[Lot])
	if err != nil {
		return nil, fmt.Errorf("lotRepo.getMy: %w", storage.ErrRepo(err))
	}
	if lots == nil {
		lots = []Lot{}
	}
	return lots, nil
}

func (r *Repo) list(ctx context.Context) ([]Lot, error) {
	rows, err := r.db.Query(ctx, "SELECT * FROM lots WHERE status IN ($1, $2) ORDER BY id DESC", Active, Finished)
	if err != nil {
		return nil, fmt.Errorf("lotRepo.list: %w", storage.ErrRepo(err))
	}
	lots, err := pgx.CollectRows(rows, pgx.RowToStructByName[Lot])
	if err != nil {
		return nil, fmt.Errorf("lotRepo.list: %w", storage.ErrRepo(err))
	}
	if lots == nil {
		lots = []Lot{}
	}
	return lots, nil
}

func (r *Repo) cancel(ctx context.Context, id int64, sellerId uuid.UUID) error {
	res, err := r.db.Exec(ctx, `
		UPDATE lots 
		SET status = $1 
		WHERE id = $2 AND seller_id = $3 
		  AND (status IN ($4, $5) OR (status = $6 AND started_at > now() + INTERVAL '1 hour'))`,
		Cancelled, id, sellerId, Draft, Approved, Active,
	)
	if err != nil {
		return fmt.Errorf("lotRepo.cancel: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("lotRepo.cancel: %w", storage.ErrNotFound)
	}
	return nil
}

func (r *Repo) getLotForCancel(ctx context.Context, id int64) (Lot, error) {
	var lot Lot
	row, err := r.db.Query(ctx, `
		SELECT id, seller_id, item_id, status, winner_id, start_amount, min_step, finish_amount, title, description, created_at, started_at, ends_at, finished_at 
		FROM lots 
		WHERE id = $1 
		FOR UPDATE`, id)
	if err != nil {
		return lot, fmt.Errorf("lotRepo.getLotForCancel: %w", storage.ErrRepo(err))
	}
	lot, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[Lot])
	if err != nil {
		return lot, fmt.Errorf("lotRepo.getLotForCancel: %w", storage.ErrRepo(err))
	}
	return lot, nil
}

func (r *Repo) setStatusCancelled(ctx context.Context, id int64) error {
	res, err := r.db.Exec(ctx, "UPDATE lots SET status = $1 WHERE id = $2", Cancelled, id)
	if err != nil {
		return fmt.Errorf("lotRepo.setStatusCancelled: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("lotRepo.setStatusCancelled: %w", storage.ErrNotFound)
	}
	return nil
}

func (r *Repo) getByIdForUpdate(ctx context.Context, id int64) (Lot, error) {
	var lot Lot
	row, err := r.db.Query(ctx, `
		SELECT l.id, l.seller_id, l.item_id, l.status, l.winner_id, l.start_amount, l.min_step, l.finish_amount, l.title, l.description, l.created_at, l.started_at, l.ends_at, l.finished_at 
		FROM lots l 
		WHERE l.id = $1 AND l.status = 'active' AND l.started_at IS NOT NULL AND l.started_at <= now()
		  AND (
		      (l.ends_at IS NOT NULL AND l.ends_at > now())
		      OR EXISTS (
		          SELECT 1 FROM bids b 
		          WHERE b.lot_id = l.id AND b.created_at > now() - INTERVAL '30 seconds'
		      )
		  )
		FOR UPDATE`, id)
	if err != nil {
		return lot, fmt.Errorf("lotRepo.getByIdForUpdate: %w", storage.ErrRepo(err))
	}
	lot, err = pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[Lot])
	if err != nil {
		return lot, fmt.Errorf("lotRepo.getByIdForUpdate: %w", storage.ErrRepo(err))
	}
	return lot, nil
}

func (r *Repo) createBid(ctx context.Context, idLot int64, uid uuid.UUID, amount int) error {
	_, err := r.db.Exec(ctx, "INSERT INTO bids (lot_id, user_id, amount) VALUES ($1, $2, $3)", idLot, uid, amount)
	if err != nil {
		return fmt.Errorf("lotRepo.createBid: %w", storage.ErrRepo(err))
	}
	return nil
}

func (r *Repo) getLastBid(ctx context.Context, idLot int64) (Bid, error) {
	row, err := r.db.Query(ctx, `
		SELECT id, lot_id, user_id, amount, created_at 
		FROM bids 
		WHERE lot_id = $1 
		ORDER BY id DESC 
		LIMIT 1`, idLot)
	if err != nil {
		return Bid{}, fmt.Errorf("lotRepo.getLastBid: %w", storage.ErrRepo(err))
	}
	bid, err := pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[Bid])
	if err != nil {
		return Bid{}, fmt.Errorf("lotRepo.getLastBid: %w", storage.ErrRepo(err))
	}
	return bid, nil
}

func (r *Repo) getLotBids(ctx context.Context, idLot int64) ([]Bid, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, lot_id, user_id, amount, created_at
		FROM bids
		WHERE lot_id = $1
		ORDER BY id DESC`, idLot)
	if err != nil {
		return nil, fmt.Errorf("lotRepo.getLotBids: %w", storage.ErrRepo(err))
	}
	bids, err := pgx.CollectRows(rows, pgx.RowToStructByName[Bid])
	if err != nil {
		return nil, fmt.Errorf("lotRepo.getLotBids: %w", storage.ErrRepo(err))
	}
	if bids == nil {
		bids = []Bid{}
	}
	return bids, nil
}

func (r *Repo) getUserForUpdate(ctx context.Context, uid uuid.UUID) (user.User, error) {
	var u user.User
	row := r.db.QueryRow(ctx, "SELECT id, name, avatar_id, email, deleted_at, balance, hold, created_at FROM users WHERE id = $1 FOR UPDATE", uid)
	err := row.Scan(&u.ID, &u.Name, &u.AvatarID, &u.Email, &u.DeletedAt, &u.Balance, &u.Hold, &u.CreatedAt)
	if err != nil {
		return u, fmt.Errorf("userRepo.getUser: %w", storage.ErrRepo(err))
	}
	return u, nil
}

// changeHold передается контекст, uid и изменение changeHold тоесть увеличить на 10 (changeHold=10) или уменьшить на 20 (changeHold=-20)
func (r *Repo) changeHold(ctx context.Context, uid uuid.UUID, changeHold int) error {
	res, err := r.db.Exec(ctx, "UPDATE users SET hold = hold + $1 WHERE id = $2 ", changeHold, uid)
	if err != nil {
		return fmt.Errorf("lotRepo.changeHold: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("lotRepo.changeHold: %w", storage.ErrNotFound)
	}
	return nil
}

func (r *Repo) approve(ctx context.Context, id int64) error {
	res, err := r.db.Exec(ctx, `
		UPDATE lots
		SET status = CASE
			WHEN ((description->>'auto_activate')::boolean = true)
			     AND started_at IS NOT NULL AND ends_at IS NOT NULL AND started_at > now() + INTERVAL '1 hour'
			THEN 'active'::text
			ELSE 'approved'::text
		END
		WHERE id = $1 AND status = $2`,
		id, PendingReview,
	)
	if err != nil {
		return fmt.Errorf("lotRepo.approve: %w", storage.ErrRepo(err))
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("lotRepo.approve: %w", storage.ErrNotFound)
	}
	return nil
}

func (r *Repo) allPendingReview(ctx context.Context) ([]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id 
		FROM lots 
		WHERE status = $1 
		ORDER BY id ASC`, PendingReview)
	if err != nil {
		return nil, fmt.Errorf("lotRepo.allPendingReview: %w", storage.ErrRepo(err))
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("lotRepo.allPendingReview: %w", storage.ErrRepo(err))
	}
	return ids, nil
}

func (r *Repo) getLotForReview(ctx context.Context, id int64) (Lot, error) {
	row, err := r.db.Query(ctx, `
		SELECT id, seller_id, item_id, status, winner_id, start_amount, min_step, finish_amount, title, description, created_at, started_at, ends_at, finished_at 
		FROM lots 
		WHERE id = $1 AND status = $2 
		FOR UPDATE SKIP LOCKED`, id, PendingReview)
	if err != nil {
		return Lot{}, fmt.Errorf("lotRepo.getLotForReview: %w", storage.ErrRepo(err))
	}
	lot, err := pgx.CollectExactlyOneRow(row, pgx.RowToStructByName[Lot])
	if err != nil {
		return Lot{}, fmt.Errorf("lotRepo.getLotForReview: %w", storage.ErrRepo(err))
	}
	return lot, nil
}

func (r *Repo) reject(ctx context.Context, id int64, reason string) error {
	var err error
	if reason != "" {
		_, err = r.db.Exec(ctx, `
			UPDATE lots 
			SET status = $1, description = jsonb_set(COALESCE(description, '{}'::jsonb), '{reject_reason}', to_jsonb($2::text))
			WHERE id = $3 AND status = $4`,
			Rejected, reason, id, PendingReview)
	} else {
		_, err = r.db.Exec(ctx, `
			UPDATE lots 
			SET status = $1 
			WHERE id = $2 AND status = $3`,
			Rejected, id, PendingReview)
	}
	if err != nil {
		return fmt.Errorf("lotRepo.reject: %w", storage.ErrRepo(err))
	}
	return nil
}

func (r *Repo) insertS3Hash(ctx context.Context, hash string) (uuid.UUID, bool, error) {
	var id uuid.UUID
	var isInserted bool
	row := r.db.QueryRow(ctx, `
		INSERT INTO s3 (hash)
		VALUES ($1)
		ON CONFLICT (hash) DO UPDATE SET hash = EXCLUDED.hash
		RETURNING id, (xmax = 0) AS is_inserted
	`, hash)
	err := row.Scan(&id, &isInserted)
	if err != nil {
		return uuid.Nil(), false, fmt.Errorf("lotRepo.insertS3Hash: %w", storage.ErrRepo(err))
	}
	return id, isInserted, nil
}

// lockCandidateExpiredLots блокирует строки устаревших лотов (draft, rejected, cancelled > 30 дней)
// с помощью FOR UPDATE SKIP LOCKED, гарантируя, что во время цикла очистки эти лоты не могут
// параллельно редактироваться или активироваться.
func (r *Repo) lockCandidateExpiredLots(ctx context.Context) ([]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id
		FROM lots
		WHERE status IN ('draft', 'rejected', 'cancelled')
		  AND created_at < now() - INTERVAL '30 days'
		  AND (
		      (description->'images' IS NOT NULL AND jsonb_array_length(COALESCE(description->'images', '[]'::jsonb)) > 0)
		      OR
		      (description->'photo' IS NOT NULL AND jsonb_array_length(COALESCE(description->'photo', '[]'::jsonb)) > 0)
		  )
		FOR UPDATE SKIP LOCKED
	`)
	if err != nil {
		return nil, fmt.Errorf("lotRepo.lockCandidateExpiredLots: %w", storage.ErrRepo(err))
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("lotRepo.lockCandidateExpiredLots scan: %w", storage.ErrRepo(err))
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// getExpiredPhotoKeysForLockedLots извлекает ключи фото из заблокированных лотов,
// исключая любые фото, которые используются в защищенных лотах (pending_review, approved, active, finished),
// в свежих черновиках (< 30 дней), а также в таблицах items и users.
func (r *Repo) getExpiredPhotoKeysForLockedLots(ctx context.Context, lockedLotIDs []int64) ([]string, error) {
	if len(lockedLotIDs) == 0 {
		return nil, nil
	}

	rows, err := r.db.Query(ctx, `
		WITH locked_photos AS (
			SELECT DISTINCT regexp_replace(jsonb_array_elements_text(COALESCE(description->'images', description->'photo', '[]'::jsonb)), '^.*/', '') AS photo_key
			FROM lots
			WHERE id = ANY($1)
		),
		preserved_photos AS (
			SELECT DISTINCT regexp_replace(jsonb_array_elements_text(COALESCE(description->'images', description->'photo', '[]'::jsonb)), '^.*/', '') AS photo_key
			FROM lots
			WHERE NOT (id = ANY($1))
			  AND (description->'images' IS NOT NULL OR description->'photo' IS NOT NULL)
		)
		SELECT lp.photo_key
		FROM locked_photos lp
		WHERE lp.photo_key <> ''
		  AND lp.photo_key NOT IN (SELECT photo_key FROM preserved_photos WHERE photo_key <> '')
		  AND NOT EXISTS (
			  SELECT 1 FROM items WHERE items.s3_id::text = lp.photo_key
		  )
		  AND NOT EXISTS (
			  SELECT 1 FROM users WHERE users.avatar_id::text = lp.photo_key
		  )
	`, lockedLotIDs)
	if err != nil {
		return nil, fmt.Errorf("lotRepo.getExpiredPhotoKeysForLockedLots: %w", storage.ErrRepo(err))
	}
	defer rows.Close()

	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, fmt.Errorf("lotRepo.getExpiredPhotoKeysForLockedLots scan: %w", storage.ErrRepo(err))
		}
		if key != "" {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

// clearLockedLotsPhotos очищает массив фотографий в description у переданных заблокированных лотов.
func (r *Repo) clearLockedLotsPhotos(ctx context.Context, lockedLotIDs []int64) error {
	if len(lockedLotIDs) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		UPDATE lots
		SET description = description - 'photo' - 'images'
		WHERE id = ANY($1)
	`, lockedLotIDs)
	if err != nil {
		return fmt.Errorf("lotRepo.clearLockedLotsPhotos: %w", storage.ErrRepo(err))
	}
	return nil
}

// deleteS3RecordsIfUnused атомарно блокирует и удаляет запись из таблицы s3, если фото больше
// никем не используется (ни в items, ни в users, ни в любых лотах через GIN индекс).
func (r *Repo) deleteS3RecordsIfUnused(ctx context.Context, keys []string) ([]string, error) {
	if len(keys) == 0 {
		return nil, nil
	}

	rows, err := r.db.Query(ctx, `
		DELETE FROM s3
		WHERE id::text = ANY($1)
		  AND NOT EXISTS (SELECT 1 FROM items WHERE items.s3_id = s3.id)
		  AND NOT EXISTS (SELECT 1 FROM users WHERE users.avatar_id = s3.id)
		  AND NOT EXISTS (
			  SELECT 1 FROM lots
			  WHERE lots.description->'images' ? s3.id::text
			     OR lots.description->'photo' ? ('/api/lot/photo/' || s3.id::text)
			     OR lots.description->'photo' ? (s3.id::text)
			     OR lots.description::text LIKE ('%' || s3.id::text || '%')
		  )
		RETURNING id::text
	`, keys)
	if err != nil {
		return nil, fmt.Errorf("lotRepo.deleteS3RecordsIfUnused: %w", storage.ErrRepo(err))
	}
	defer rows.Close()

	var deleted []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		deleted = append(deleted, d)
	}
	return deleted, nil
}

// isOrphanPhotoReferenced проверяет, прикреплена ли неприкрепленная фотография к какому-либо лоту, предмету или аватару.
func (r *Repo) isOrphanPhotoReferenced(ctx context.Context, key string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM items WHERE items.s3_id::text = $1
			UNION ALL
			SELECT 1 FROM users WHERE users.avatar_id::text = $1
			UNION ALL
			SELECT 1 FROM lots
			WHERE lots.description->'images' ? ($1)
			   OR lots.description->'photo' ? ('/api/lot/photo/' || $1)
			   OR lots.description->'photo' ? ($1)
			   OR lots.description::text LIKE ('%' || $1 || '%')
		)
	`, key).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("lotRepo.isOrphanPhotoReferenced: %w", storage.ErrRepo(err))
	}
	return exists, nil
}
