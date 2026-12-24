package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver that database/sql opens
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const adColumns = `id, title, price_cents, photo_url, user_id::text, created_at`

// DAO is a PostgreSQL-backed ad store.
type DAO struct {
	db *sql.DB
	// tx is set when the DAO is scoped to a transaction opened by WithTx.
	tx *sql.Tx
}

// queryRunner is the subset of *sql.DB and *sql.Tx the queries need.
type queryRunner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type poolConfig struct{ maxOpen, maxIdle int }

// Option customizes the connection pool opened by New.
type Option func(*poolConfig)

// WithPool sets the maximum number of open and idle connections. Non-positive values keep the default.
func WithPool(maxOpen, maxIdle int) Option {
	return func(c *poolConfig) {
		if maxOpen > 0 {
			c.maxOpen = maxOpen
		}

		if maxIdle > 0 {
			c.maxIdle = maxIdle
		}
	}
}

// New opens a connection pool to the given DSN and checks that the database is reachable. The caller is responsible for calling Close.
func New(ctx context.Context, dsn string, opts ...Option) (*DAO, error) {
	pool := poolConfig{maxOpen: 10, maxIdle: 5}
	for _, opt := range opts {
		opt(&pool)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("unable to open database: %w", err)
	}

	db.SetMaxOpenConns(pool.maxOpen)
	db.SetMaxIdleConns(pool.maxIdle)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("unable to reach database: %w", err)
	}

	return &DAO{db: db}, nil
}

// DB returns the underlying connection pool, for instrumentation.
func (d *DAO) DB() *sql.DB { return d.db }

// Close releases the connection pool.
func (d *DAO) Close() error {
	if err := d.db.Close(); err != nil {
		return fmt.Errorf("unable to close database: %w", err)
	}

	return nil
}

// runner returns the transaction the DAO is scoped to, or the connection pool.
func (d *DAO) runner() queryRunner {
	if d.tx != nil {
		return d.tx
	}

	return d.db
}

// Begin opens a transaction. Every call made on the returned Tx is part of it, and the caller must end it with Commit or Rollback.
func (d *DAO) Begin(ctx context.Context) (adsdao.Tx, error) {
	if d.tx != nil {
		return nil, errors.New("unable to open a nested transaction")
	}

	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("unable to begin transaction: %w", err)
	}

	return &DAO{db: d.db, tx: tx}, nil
}

// Commit applies every change made through the transaction.
func (d *DAO) Commit() error {
	if d.tx == nil {
		return errors.New("unable to commit outside a transaction")
	}

	if err := d.tx.Commit(); err != nil {
		return fmt.Errorf("unable to commit transaction: %w", err)
	}

	return nil
}

// Rollback discards every change made through the transaction. Calling it on an already committed transaction does nothing, so `defer func() { _ = tx.Rollback() }()` is a safe guard.
func (d *DAO) Rollback() error {
	if d.tx == nil {
		return errors.New("unable to roll back outside a transaction")
	}

	if err := d.tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return fmt.Errorf("unable to roll back transaction: %w", err)
	}

	return nil
}

// The three listing orders. The text only ever comes from these constants, never from a caller. Postgres cannot type a parameter the query does not mention, so each query numbers only the parameters it uses: $1 to $5 are the filters and the limit, then the cursor is ($6 date, $7 id) when sorting by date and ($6 id, $7 price) when sorting by price.
const (
	searchHead = `
		SELECT ` + adColumns + `
		FROM ads
		WHERE deleted_at IS NULL
		  AND ($1 = '' OR user_id::text = $1)
		  AND ($2 = 0 OR price_cents >= $2)
		  AND ($3 = 0 OR price_cents <= $3)
		  AND ($4 = '' OR title ILIKE '%' || $4 || '%')
		  AND `
	searchTail = `
		LIMIT NULLIF($5::int, 0)`

	searchNewest    = searchHead + `($6::timestamptz IS NULL OR (created_at, id) < ($6::timestamptz, $7::bigint))` + ` ORDER BY created_at DESC, id DESC` + searchTail
	searchPriceAsc  = searchHead + `($7::bigint IS NULL OR (price_cents, id) > ($7::bigint, $6::bigint))` + ` ORDER BY price_cents ASC, id ASC` + searchTail
	searchPriceDesc = searchHead + `($7::bigint IS NULL OR (price_cents, id) < ($7::bigint, $6::bigint))` + ` ORDER BY price_cents DESC, id DESC` + searchTail
)

// SearchAds returns the ads matching the filters, in the requested order.
func (d *DAO) SearchAds(ctx context.Context, req adsdao.SearchAdsRequest) ([]domain.Ad, error) {
	query := searchNewest

	switch req.Sort {
	case domain.SortPriceAsc:
		query = searchPriceAsc
	case domain.SortPriceDesc:
		query = searchPriceDesc
	case domain.SortNewest, "":
	default:
		return nil, fmt.Errorf("unable to search ads: unknown sort %q", req.Sort)
	}

	args := []any{
		req.OwnerID,
		req.MinPriceCents,
		req.MaxPriceCents,
		escapeLike(req.Title),
		int64(req.Limit),
	}

	switch {
	case query == searchNewest && req.After != nil:
		args = append(args, req.After.CreatedAt, int64(req.After.ID))
	case query == searchNewest:
		args = append(args, nil, nil)
	case req.After != nil:
		args = append(args, int64(req.After.ID), req.After.PriceCents)
	default:
		args = append(args, nil, nil)
	}

	rows, err := d.runner().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("unable to search ads: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ads []domain.Ad
	for rows.Next() {
		var ad domain.Ad
		if err := rows.Scan(&ad.ID, &ad.Title, &ad.Price, &ad.PhotoURL, &ad.UserID, &ad.CreatedAt); err != nil {
			return nil, fmt.Errorf("unable to scan ad: %w", err)
		}

		ads = append(ads, ad)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("unable to read ads: %w", err)
	}

	return ads, nil
}

// GetAdByID returns a single ad, or dao.ErrNotFound.
func (d *DAO) GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error) {
	const query = `SELECT ` + adColumns + ` FROM ads WHERE id = $1 AND deleted_at IS NULL`

	ad, err := scanAd(d.runner().QueryRowContext(ctx, query, int64(id)))
	if err != nil {
		return domain.Ad{}, fmt.Errorf("unable to get ad: %w", err)
	}

	return ad, nil
}

// CreateAd inserts an ad and returns its generated identifier.
func (d *DAO) CreateAd(ctx context.Context, req adsdao.CreateAdRequest) (domain.AdID, error) {
	const query = `
		INSERT INTO ads (title, price_cents, photo_url, user_id)
		VALUES ($1, $2, $3, $4::uuid)
		RETURNING id`

	var id domain.AdID
	err := d.runner().QueryRowContext(ctx, query, req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return 0, fmt.Errorf("unable to create ad: %w", adsdao.ErrUnknownOwner)
		}

		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	return id, nil
}

// UpdateAd changes the given fields of an ad owned by owner and returns it, or returns dao.ErrNotFound.
func (d *DAO) UpdateAd(ctx context.Context, id domain.AdID, owner domain.UserID, req adsdao.UpdateAdRequest) (domain.Ad, error) {
	const query = `
		UPDATE ads
		SET title       = COALESCE($3::text, title),
		    price_cents = COALESCE($4::bigint, price_cents),
		    photo_url   = COALESCE($5::text, photo_url),
		    updated_at  = now()
		WHERE id = $1 AND user_id = $2::uuid AND deleted_at IS NULL
		RETURNING ` + adColumns

	ad, err := scanAd(d.runner().QueryRowContext(ctx, query, int64(id), string(owner), req.Title, req.PriceCents, req.PhotoURL))
	if err != nil {
		return domain.Ad{}, fmt.Errorf("unable to update ad: %w", err)
	}

	return ad, nil
}

// DeleteAd hides an ad owned by owner (soft delete), or returns dao.ErrNotFound.
func (d *DAO) DeleteAd(ctx context.Context, id domain.AdID, owner domain.UserID) error {
	const query = `UPDATE ads SET deleted_at = now(), updated_at = now() WHERE id = $1 AND user_id = $2::uuid AND deleted_at IS NULL`

	res, err := d.runner().ExecContext(ctx, query, int64(id), string(owner))
	if err != nil {
		return fmt.Errorf("unable to delete ad: %w", err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("unable to read deleted rows: %w", err)
	}

	if affected == 0 {
		return fmt.Errorf("unable to delete ad: %w", adsdao.ErrNotFound)
	}

	return nil
}

// LockPublications takes a transaction-scoped advisory lock on the owner, so that two concurrent publications cannot both pass the quota check.
func (d *DAO) LockPublications(ctx context.Context, owner domain.UserID) error {
	if d.tx == nil {
		return errors.New("unable to lock publications outside a transaction")
	}

	if _, err := d.tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "ad_publications:"+string(owner)); err != nil {
		return fmt.Errorf("unable to lock publications: %w", err)
	}

	return nil
}

// ListPublications returns, oldest first, the moments owner published an ad since the given time.
func (d *DAO) ListPublications(ctx context.Context, owner domain.UserID, since time.Time) ([]time.Time, error) {
	const query = `SELECT published_at FROM ad_publications WHERE user_id = $1::uuid AND published_at > $2 ORDER BY published_at`

	rows, err := d.runner().QueryContext(ctx, query, string(owner), since)
	if err != nil {
		return nil, fmt.Errorf("unable to list publications: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var published []time.Time
	for rows.Next() {
		var at time.Time
		if err := rows.Scan(&at); err != nil {
			return nil, fmt.Errorf("unable to scan publication: %w", err)
		}

		published = append(published, at)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("unable to read publications: %w", err)
	}

	return published, nil
}

// RecordPublication logs that owner just published an ad.
func (d *DAO) RecordPublication(ctx context.Context, owner domain.UserID) error {
	if _, err := d.runner().ExecContext(ctx, `INSERT INTO ad_publications (user_id) VALUES ($1::uuid)`, string(owner)); err != nil {
		return fmt.Errorf("unable to record publication: %w", err)
	}

	return nil
}

// GetImportBatch returns a recorded bulk import, or dao.ErrNotFound.
func (d *DAO) GetImportBatch(ctx context.Context, owner domain.UserID, key string) (adsdao.ImportBatch, error) {
	const query = `SELECT request_hash, ad_ids FROM import_batches WHERE user_id = $1::uuid AND idempotency_key = $2`

	var (
		batch adsdao.ImportBatch
		raw   []byte
	)

	if err := d.runner().QueryRowContext(ctx, query, string(owner), key).Scan(&batch.RequestHash, &raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return adsdao.ImportBatch{}, adsdao.ErrNotFound
		}

		return adsdao.ImportBatch{}, fmt.Errorf("unable to get import batch: %w", err)
	}

	if err := json.Unmarshal(raw, &batch.AdIDs); err != nil {
		return adsdao.ImportBatch{}, fmt.Errorf("unable to decode import batch: %w", err)
	}

	return batch, nil
}

// SaveImportBatch records a bulk import, or returns dao.ErrImportExists when the key was already used.
func (d *DAO) SaveImportBatch(ctx context.Context, owner domain.UserID, key string, batch adsdao.ImportBatch) error {
	const query = `INSERT INTO import_batches (user_id, idempotency_key, request_hash, ad_ids) VALUES ($1::uuid, $2, $3, $4)`

	raw, err := json.Marshal(batch.AdIDs)
	if err != nil {
		return fmt.Errorf("unable to encode import batch: %w", err)
	}

	if _, err := d.runner().ExecContext(ctx, query, string(owner), key, batch.RequestHash, raw); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("unable to save import batch: %w", adsdao.ErrImportExists)
		}

		return fmt.Errorf("unable to save import batch: %w", err)
	}

	return nil
}

// likeEscaper neutralizes the characters that are wildcards in a LIKE pattern, so that a title search is always a plain substring search.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLike(s string) string { return likeEscaper.Replace(s) }

// Ping checks that the database is reachable.
func (d *DAO) Ping(ctx context.Context) error {
	if err := d.db.PingContext(ctx); err != nil {
		return fmt.Errorf("unable to reach database: %w", err)
	}

	return nil
}

// PurgeOldRecords deletes the publication log entries older than publicationsBefore, the import records older than importsBefore and the ads deleted before deletedAdsBefore. Each only serves a limited time: the quota window, the idempotency retention and the grace period to restore an ad.
func (d *DAO) PurgeOldRecords(ctx context.Context, publicationsBefore, importsBefore, deletedAdsBefore time.Time) error {
	if _, err := d.db.ExecContext(ctx, `DELETE FROM ad_publications WHERE published_at < $1`, publicationsBefore); err != nil {
		return fmt.Errorf("unable to purge publications: %w", err)
	}

	if _, err := d.db.ExecContext(ctx, `DELETE FROM import_batches WHERE created_at < $1`, importsBefore); err != nil {
		return fmt.Errorf("unable to purge import batches: %w", err)
	}

	if _, err := d.db.ExecContext(ctx, `DELETE FROM ads WHERE deleted_at IS NOT NULL AND deleted_at < $1`, deletedAdsBefore); err != nil {
		return fmt.Errorf("unable to purge deleted ads: %w", err)
	}

	return nil
}

func scanAd(row *sql.Row) (domain.Ad, error) {
	var ad domain.Ad
	if err := row.Scan(&ad.ID, &ad.Title, &ad.Price, &ad.PhotoURL, &ad.UserID, &ad.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Ad{}, adsdao.ErrNotFound
		}

		return domain.Ad{}, err
	}

	return ad, nil
}
