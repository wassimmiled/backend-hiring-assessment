package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

var adCols = []string{"id", "title", "price_cents", "photo_url", "user_id", "created_at"}

func newMockDAO(t *testing.T) (*DAO, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return &DAO{db: db}, mock
}

func TestSearchAds(t *testing.T) {
	ctx := context.Background()
	createdAt := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("returns matching ads", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		rows := sqlmock.NewRows(adCols).
			AddRow(int64(1), "bike", int64(5000), "https://example.com/bike.jpg", "user-1", createdAt).
			AddRow(int64(2), "scooter", int64(12000), "https://example.com/scooter.jpg", "user-2", createdAt)
		mock.ExpectQuery("SELECT").
			WithArgs("", int64(0), int64(0), "", int64(0), nil, nil).
			WillReturnRows(rows)

		got, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{})

		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, domain.AdID(1), got[0].ID)
		assert.Equal(t, "bike", got[0].Title)
		assert.Equal(t, int64(5000), got[0].Price)
		assert.Equal(t, domain.AdID(2), got[1].ID)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns nil when no ads match", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT").
			WithArgs("", int64(0), int64(0), "bike", int64(0), nil, nil).
			WillReturnRows(sqlmock.NewRows(adCols))

		got, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{Title: "bike"})

		require.NoError(t, err)
		assert.Nil(t, got)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error when query fails", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("db down")
		mock.ExpectQuery("SELECT").
			WithArgs("", int64(0), int64(0), "", int64(0), nil, nil).
			WillReturnError(boom)

		_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{})

		require.Error(t, err)
		assert.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestSearchAdsPagination(t *testing.T) {
	ctx := context.Background()
	createdAt := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("passes the limit and the cursor to the query", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		after := domain.AdCursor{CreatedAt: createdAt, ID: 7}
		mock.ExpectQuery("ORDER BY created_at DESC, id DESC").
			WithArgs("", int64(0), int64(0), "", int64(21), createdAt, int64(7)).
			WillReturnRows(sqlmock.NewRows(adCols))

		_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{Limit: 21, After: &after})

		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestSearchAdsSort(t *testing.T) {
	ctx := context.Background()
	after := domain.AdCursor{PriceCents: 500, ID: 7}

	for sort, want := range map[domain.SortOrder]string{
		domain.SortNewest:    "ORDER BY created_at DESC, id DESC",
		domain.SortPriceAsc:  "ORDER BY price_cents ASC, id ASC",
		domain.SortPriceDesc: "ORDER BY price_cents DESC, id DESC",
	} {
		t.Run(string(sort), func(t *testing.T) {
			dao, mock := newMockDAO(t)
			mock.ExpectQuery(want).WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).WillReturnRows(sqlmock.NewRows(adCols))

			_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{Sort: sort, After: &after})

			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}

	t.Run("refuses an unknown order", func(t *testing.T) {
		dao, _ := newMockDAO(t)

		_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{Sort: "title; DROP TABLE ads"})

		assert.Error(t, err)
	})
}

func TestGetAdByID(t *testing.T) {
	ctx := context.Background()
	createdAt := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("returns ad on success", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		rows := sqlmock.NewRows(adCols).
			AddRow(int64(42), "mountain bike", int64(15000), "https://example.com/bike.jpg", "user-1", createdAt)
		mock.ExpectQuery("SELECT").
			WithArgs(int64(42)).
			WillReturnRows(rows)

		got, err := dao.GetAdByID(ctx, 42)

		require.NoError(t, err)
		assert.Equal(t, domain.AdID(42), got.ID)
		assert.Equal(t, "mountain bike", got.Title)
		assert.Equal(t, int64(15000), got.Price)
		assert.Equal(t, domain.UserID("user-1"), got.UserID)
		assert.Equal(t, createdAt, got.CreatedAt)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns ErrNotFound when no row", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT").
			WithArgs(int64(99)).
			WillReturnRows(sqlmock.NewRows(adCols))

		_, err := dao.GetAdByID(ctx, 99)

		require.Error(t, err)
		assert.ErrorIs(t, err, adsdao.ErrNotFound)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error on query failure", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("connection reset")
		mock.ExpectQuery("SELECT").
			WithArgs(int64(1)).
			WillReturnError(boom)

		_, err := dao.GetAdByID(ctx, 1)

		require.Error(t, err)
		assert.ErrorIs(t, err, boom)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestCreateAd(t *testing.T) {
	ctx := context.Background()
	req := adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}

	t.Run("returns generated ID on success", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))

		got, err := dao.CreateAd(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, domain.AdID(7), got)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns ErrUnknownOwner on FK violation", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		pgErr := &pgconn.PgError{Code: "23503"}
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnError(pgErr)

		_, err := dao.CreateAd(ctx, req)

		require.Error(t, err)
		assert.ErrorIs(t, err, adsdao.ErrUnknownOwner)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error on other failures", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("db down")
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnError(boom)

		_, err := dao.CreateAd(ctx, req)

		require.Error(t, err)
		assert.ErrorIs(t, err, boom)
		assert.NotErrorIs(t, err, adsdao.ErrUnknownOwner)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestTransaction(t *testing.T) {
	ctx := context.Background()
	req := adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}

	t.Run("commits every call made on the transaction", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(2)))
		mock.ExpectCommit()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		first, err := tx.CreateAd(ctx, req)
		require.NoError(t, err)
		second, err := tx.CreateAd(ctx, req)
		require.NoError(t, err)

		require.NoError(t, tx.Commit())
		assert.Equal(t, domain.AdID(1), first)
		assert.Equal(t, domain.AdID(2), second)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rolls back without committing", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectQuery("INSERT").
			WithArgs(req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID)).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(1)))
		mock.ExpectRollback()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		_, err = tx.CreateAd(ctx, req)
		require.NoError(t, err)

		require.NoError(t, tx.Rollback())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns error when the transaction cannot be opened", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		boom := errors.New("db down")
		mock.ExpectBegin().WillReturnError(boom)

		tx, err := dao.Begin(ctx)

		require.Error(t, err)
		assert.ErrorIs(t, err, boom)
		assert.Nil(t, tx)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rollback after commit does nothing", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectCommit()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)
		require.NoError(t, tx.Commit())

		require.NoError(t, tx.Rollback())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rejects a nested transaction", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectRollback()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		_, nestedErr := tx.(*DAO).Begin(ctx)

		require.Error(t, nestedErr)
		require.NoError(t, tx.Rollback())
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("refuses commit and rollback outside a transaction", func(t *testing.T) {
		dao, _ := newMockDAO(t)

		require.Error(t, dao.Commit())
		require.Error(t, dao.Rollback())
	})
}

func TestDeleteAd(t *testing.T) {
	ctx := context.Background()

	t.Run("deletes the ad", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("UPDATE ads SET deleted_at").WithArgs(int64(1), "user-1").WillReturnResult(sqlmock.NewResult(0, 1))

		require.NoError(t, dao.DeleteAd(ctx, 1, "user-1"))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns ErrNotFound when no row is deleted", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("UPDATE ads SET deleted_at").WithArgs(int64(1), "user-1").WillReturnResult(sqlmock.NewResult(0, 0))

		assert.ErrorIs(t, dao.DeleteAd(ctx, 1, "user-1"), adsdao.ErrNotFound)
	})

	t.Run("wraps database errors", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		dbErr := errors.New("db down")
		mock.ExpectExec("UPDATE ads SET deleted_at").WithArgs(int64(1), "user-1").WillReturnError(dbErr)

		assert.ErrorIs(t, dao.DeleteAd(ctx, 1, "user-1"), dbErr)
	})
}

func TestImportBatch(t *testing.T) {
	ctx := context.Background()
	batch := adsdao.ImportBatch{RequestHash: "h", AdIDs: []domain.AdID{1, 2}}

	t.Run("saves a batch", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("INSERT INTO import_batches").
			WithArgs("user-1", "k1", "h", []byte("[1,2]")).
			WillReturnResult(sqlmock.NewResult(0, 1))

		require.NoError(t, dao.SaveImportBatch(ctx, "user-1", "k1", batch))
	})

	t.Run("maps a duplicate key to ErrImportExists", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("INSERT INTO import_batches").WillReturnError(&pgconn.PgError{Code: "23505"})

		assert.ErrorIs(t, dao.SaveImportBatch(ctx, "user-1", "k1", batch), adsdao.ErrImportExists)
	})

	t.Run("reads a batch", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT request_hash, ad_ids FROM import_batches").
			WithArgs("user-1", "k1").
			WillReturnRows(sqlmock.NewRows([]string{"request_hash", "ad_ids"}).AddRow("h", []byte("[1,2]")))

		got, err := dao.GetImportBatch(ctx, "user-1", "k1")

		require.NoError(t, err)
		assert.Equal(t, batch, got)
	})

	t.Run("returns ErrNotFound when the key is unknown", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT request_hash, ad_ids FROM import_batches").
			WillReturnRows(sqlmock.NewRows([]string{"request_hash", "ad_ids"}))

		_, err := dao.GetImportBatch(ctx, "user-1", "k1")

		assert.ErrorIs(t, err, adsdao.ErrNotFound)
	})
}

func TestPublications(t *testing.T) {
	ctx := context.Background()
	since := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("lists publications since a time", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		first, second := since.Add(time.Hour), since.Add(2*time.Hour)
		mock.ExpectQuery("SELECT published_at FROM ad_publications").
			WithArgs("user-1", since).
			WillReturnRows(sqlmock.NewRows([]string{"published_at"}).AddRow(first).AddRow(second))

		got, err := dao.ListPublications(ctx, "user-1", since)

		require.NoError(t, err)
		assert.Equal(t, []time.Time{first, second}, got)
	})

	t.Run("records a publication", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("INSERT INTO ad_publications").WithArgs("user-1").WillReturnResult(sqlmock.NewResult(1, 1))

		require.NoError(t, dao.RecordPublication(ctx, "user-1"))
	})

	t.Run("locks inside a transaction only", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		assert.Error(t, dao.LockPublications(ctx, "user-1"))

		mock.ExpectBegin()
		mock.ExpectExec("pg_advisory_xact_lock").WillReturnResult(sqlmock.NewResult(0, 0))
		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		require.NoError(t, tx.LockPublications(ctx, "user-1"))
	})
}

func TestEscapeLike(t *testing.T) {
	assert.Equal(t, `100\% real\_deal`, escapeLike(`100% real_deal`))
	assert.Equal(t, `a\\b`, escapeLike(`a\b`))
	assert.Equal(t, "bike", escapeLike("bike"))
}

func TestPurgeOldRecords(t *testing.T) {
	dao, mock := newMockDAO(t)
	before := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectExec("DELETE FROM ad_publications").WithArgs(before).WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectExec("DELETE FROM import_batches").WithArgs(before).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM ads WHERE deleted_at").WithArgs(before).WillReturnResult(sqlmock.NewResult(0, 2))

	require.NoError(t, dao.PurgeOldRecords(context.Background(), before, before, before))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpdateAd(t *testing.T) {
	ctx := context.Background()
	createdAt := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	title := "new title"

	t.Run("returns the updated ad", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("UPDATE ads").
			WithArgs(int64(7), "user-1", &title, nil, nil).
			WillReturnRows(sqlmock.NewRows(adCols).AddRow(int64(7), title, int64(100), "https://example.com/a.jpg", "user-1", createdAt))

		got, err := dao.UpdateAd(ctx, 7, "user-1", adsdao.UpdateAdRequest{Title: &title})

		require.NoError(t, err)
		assert.Equal(t, title, got.Title)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns ErrNotFound when the ad does not exist or is not owned", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("UPDATE ads").WillReturnRows(sqlmock.NewRows(adCols))

		_, err := dao.UpdateAd(ctx, 7, "user-2", adsdao.UpdateAdRequest{Title: &title})

		assert.ErrorIs(t, err, adsdao.ErrNotFound)
	})
}
