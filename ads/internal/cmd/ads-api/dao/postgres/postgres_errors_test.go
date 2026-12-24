package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

var errBoom = errors.New("boom")

// Every query must report a database failure wrapped, never swallow it and never panic.
func TestDatabaseFailuresAreReported(t *testing.T) {
	ctx := context.Background()
	title := "t"

	// Statements that go through Exec rather than a query.
	execs := map[string]bool{"RecordPublication": true, "SaveImportBatch": true}

	for name, call := range map[string]func(*DAO) error{
		"GetAdByID": func(d *DAO) error { _, err := d.GetAdByID(ctx, 1); return err },
		"CreateAd":  func(d *DAO) error { _, err := d.CreateAd(ctx, adsdao.CreateAdRequest{}); return err },
		"UpdateAd": func(d *DAO) error {
			_, err := d.UpdateAd(ctx, 1, "u", adsdao.UpdateAdRequest{Title: &title})
			return err
		},
		"LockPublications":  nil, // needs a transaction, see below
		"ListPublications":  func(d *DAO) error { _, err := d.ListPublications(ctx, "u", time.Now()); return err },
		"RecordPublication": func(d *DAO) error { return d.RecordPublication(ctx, "u") },
		"GetImportBatch":    func(d *DAO) error { _, err := d.GetImportBatch(ctx, "u", "k"); return err },
		"SaveImportBatch":   func(d *DAO) error { return d.SaveImportBatch(ctx, "u", "k", adsdao.ImportBatch{}) },
		"SearchAds":         func(d *DAO) error { _, err := d.SearchAds(ctx, adsdao.SearchAdsRequest{}); return err },
	} {
		if call == nil {
			continue
		}

		t.Run(name, func(t *testing.T) {
			dao, mock := newMockDAO(t)
			if execs[name] {
				mock.ExpectExec(".*").WillReturnError(errBoom)
			} else {
				mock.ExpectQuery(".*").WillReturnError(errBoom)
			}

			assert.ErrorIs(t, call(dao), errBoom)
		})
	}
}

func TestSearchAdsReportsUnreadableRows(t *testing.T) {
	ctx := context.Background()

	t.Run("a row that cannot be scanned", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT").WillReturnRows(
			sqlmock.NewRows(adCols).AddRow("not-a-number", "t", int64(1), "u", "user", time.Now()))

		_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{})

		assert.ErrorContains(t, err, "unable to scan ad")
	})

	t.Run("an error while reading the rows", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT").WillReturnRows(
			sqlmock.NewRows(adCols).AddRow(int64(1), "t", int64(1), "u", "user", time.Now()).RowError(0, errBoom))

		_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{})

		assert.ErrorIs(t, err, errBoom)
	})
}

func TestListPublicationsReportsUnreadableRows(t *testing.T) {
	ctx := context.Background()

	dao, mock := newMockDAO(t)
	mock.ExpectQuery("SELECT published_at").WillReturnRows(sqlmock.NewRows([]string{"published_at"}).AddRow("not a time"))

	_, err := dao.ListPublications(ctx, "u", time.Now())

	assert.ErrorContains(t, err, "unable to scan publication")

	dao, mock = newMockDAO(t)
	mock.ExpectQuery("SELECT published_at").WillReturnRows(
		sqlmock.NewRows([]string{"published_at"}).AddRow(time.Now()).RowError(0, errBoom))

	_, err = dao.ListPublications(ctx, "u", time.Now())

	assert.ErrorIs(t, err, errBoom)
}

func TestGetImportBatchRejectsCorruptedContent(t *testing.T) {
	dao, mock := newMockDAO(t)
	mock.ExpectQuery("SELECT request_hash").WillReturnRows(
		sqlmock.NewRows([]string{"request_hash", "ad_ids"}).AddRow("h", []byte("{not json")))

	_, err := dao.GetImportBatch(context.Background(), "u", "k")

	assert.ErrorContains(t, err, "unable to decode import batch")
}

func TestTransactionLifecycleErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("commit and rollback are refused outside a transaction", func(t *testing.T) {
		dao, _ := newMockDAO(t)

		assert.Error(t, dao.Commit())
		assert.Error(t, dao.Rollback())
	})

	t.Run("a transaction cannot be nested", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		_, err = tx.(*DAO).Begin(ctx)
		assert.Error(t, err)
	})

	t.Run("failures of commit, rollback and lock are reported", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectExec("pg_advisory_xact_lock").WillReturnError(errBoom)
		mock.ExpectCommit().WillReturnError(errBoom)

		tx, err := dao.Begin(ctx)
		require.NoError(t, err)

		assert.ErrorIs(t, tx.LockPublications(ctx, "u"), errBoom)
		assert.ErrorIs(t, tx.Commit(), errBoom)

		dao, mock = newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectRollback().WillReturnError(errBoom)

		tx, err = dao.Begin(ctx)
		require.NoError(t, err)

		assert.ErrorIs(t, tx.Rollback(), errBoom)
	})
}

func TestDeleteAdReportsAnUnreadableResult(t *testing.T) {
	dao, mock := newMockDAO(t)
	mock.ExpectExec("UPDATE ads SET deleted_at").WillReturnResult(sqlmock.NewErrorResult(errBoom))

	assert.ErrorIs(t, dao.DeleteAd(context.Background(), 1, "u"), errBoom)
}

func TestPurgeOldRecordsReportsEachFailure(t *testing.T) {
	ctx := context.Background()
	before := time.Now()

	for step, statements := range map[string][]string{
		"publications": {"DELETE FROM ad_publications"},
		"imports":      {"DELETE FROM ad_publications", "DELETE FROM import_batches"},
		"deleted ads":  {"DELETE FROM ad_publications", "DELETE FROM import_batches", "DELETE FROM ads"},
	} {
		t.Run(step, func(t *testing.T) {
			dao, mock := newMockDAO(t)

			for i, statement := range statements {
				if i == len(statements)-1 {
					mock.ExpectExec(statement).WillReturnError(errBoom)
				} else {
					mock.ExpectExec(statement).WillReturnResult(sqlmock.NewResult(0, 0))
				}
			}

			assert.ErrorIs(t, dao.PurgeOldRecords(ctx, before, before, before), errBoom)
		})
	}
}

func TestPingCloseAndDB(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	require.NoError(t, err)

	dao := &DAO{db: db}
	assert.Same(t, db, dao.DB())

	mock.ExpectPing()
	assert.NoError(t, dao.Ping(context.Background()))

	mock.ExpectPing().WillReturnError(errBoom)
	assert.ErrorIs(t, dao.Ping(context.Background()), errBoom)

	mock.ExpectClose()
	assert.NoError(t, dao.Close())

	// A failure to close is wrapped and reported.
	db2, mock2, err := sqlmock.New()
	require.NoError(t, err)
	mock2.ExpectClose().WillReturnError(errBoom)
	assert.ErrorIs(t, (&DAO{db: db2}).Close(), errBoom)
}

func TestNewReportsAnUnreachableDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := New(ctx, "postgres://ads:ads@127.0.0.1:1/ads?sslmode=disable&connect_timeout=1")

	assert.ErrorContains(t, err, "unable to reach database")

	_, err = New(ctx, "postgres://%zz")
	assert.Error(t, err, "an invalid connection string")
}

func TestWithPool(t *testing.T) {
	pool := poolConfig{maxOpen: 10, maxIdle: 5}

	WithPool(30, 12)(&pool)
	assert.Equal(t, poolConfig{maxOpen: 30, maxIdle: 12}, pool)

	WithPool(0, -1)(&pool)
	assert.Equal(t, poolConfig{maxOpen: 30, maxIdle: 12}, pool, "non-positive values keep what was set")
}

func TestSeed(t *testing.T) {
	ctx := context.Background()

	t.Run("loads the sample ads into an empty table", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectExec("pg_advisory_xact_lock").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("INSERT INTO ads").WillReturnResult(sqlmock.NewResult(0, 100))
		mock.ExpectCommit()

		require.NoError(t, dao.Seed(ctx))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("leaves a table that already has ads alone", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectBegin()
		mock.ExpectExec("pg_advisory_xact_lock").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
		mock.ExpectRollback()

		require.NoError(t, dao.Seed(ctx))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	for name, setup := range map[string]func(sqlmock.Sqlmock){
		"begin": func(m sqlmock.Sqlmock) { m.ExpectBegin().WillReturnError(errBoom) },
		"lock":  func(m sqlmock.Sqlmock) { m.ExpectBegin(); m.ExpectExec("pg_advisory").WillReturnError(errBoom) },
		"count": func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectExec("pg_advisory").WillReturnResult(sqlmock.NewResult(0, 0))
			m.ExpectQuery("SELECT count").WillReturnError(errBoom)
		},
		"insert": func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectExec("pg_advisory").WillReturnResult(sqlmock.NewResult(0, 0))
			m.ExpectQuery("SELECT count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			m.ExpectExec("INSERT INTO ads").WillReturnError(errBoom)
		},
		"commit": func(m sqlmock.Sqlmock) {
			m.ExpectBegin()
			m.ExpectExec("pg_advisory").WillReturnResult(sqlmock.NewResult(0, 0))
			m.ExpectQuery("SELECT count").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			m.ExpectExec("INSERT INTO ads").WillReturnResult(sqlmock.NewResult(0, 1))
			m.ExpectCommit().WillReturnError(errBoom)
		},
	} {
		t.Run("reports a failure of "+name, func(t *testing.T) {
			dao, mock := newMockDAO(t)
			setup(mock)

			assert.ErrorIs(t, dao.Seed(ctx), errBoom)
		})
	}
}

func TestMigrateReportsAnUnreachableDatabase(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)

	mock.ExpectClose()
	require.NoError(t, db.Close())

	assert.Error(t, (&DAO{db: db}).Migrate(context.Background()))
}

func TestSearchAdsPaginationArguments(t *testing.T) {
	ctx := context.Background()
	after := domain.AdCursor{PriceCents: 500, ID: 7}

	dao, mock := newMockDAO(t)
	mock.ExpectQuery("ORDER BY price_cents DESC").
		WithArgs("", int64(0), int64(0), "", int64(3), int64(7), int64(500)).
		WillReturnRows(sqlmock.NewRows(adCols))

	_, err := dao.SearchAds(ctx, adsdao.SearchAdsRequest{Sort: domain.SortPriceDesc, Limit: 3, After: &after})

	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
