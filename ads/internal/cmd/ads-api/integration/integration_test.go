//go:build integration

// Package integration tests the API against a real PostgreSQL: what the unit tests cannot prove (the SQL itself, constraints, locks, concurrency) is checked here.
//
// They run when TEST_DATABASE_URL is set, for example by `make test-integration`.
package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/postgres"
	adshttp "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/http"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
)

var (
	dao *postgres.DAO
	srv *httptest.Server
)

// fakeUsers stands in for the user service, which is not what is under test here.
type fakeUsers struct{}

func (fakeUsers) ListUsers(context.Context) ([]usersclient.User, error) { return nil, nil }

func (fakeUsers) GetUserByID(_ context.Context, id model.UserID) (usersclient.User, error) {
	return usersclient.User{UserID: id, Nickname: "nick-" + id.String()[:4]}, nil
}

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		fmt.Println("TEST_DATABASE_URL is not set: skipping the integration tests")
		os.Exit(0)
	}

	os.Exit(run(m, dsn))
}

// run isolates the tests in their own schema, so that they can run next to anything else on the same database.
func run(m *testing.M, dsn string) int {
	ctx := context.Background()
	schema := "it_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]

	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		fmt.Println("cannot open the database:", err)
		return 1
	}
	defer admin.Close()

	// The trigram extension is installed once, in public, and found through the search path.
	for _, stmt := range []string{`CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public`, `CREATE SCHEMA ` + schema} {
		if _, err := admin.ExecContext(ctx, stmt); err != nil {
			fmt.Println("cannot prepare the database:", err)
			return 1
		}
	}

	defer func() { _, _ = admin.ExecContext(ctx, `DROP SCHEMA `+schema+` CASCADE`) }()

	u, err := url.Parse(dsn)
	if err != nil {
		fmt.Println("invalid TEST_DATABASE_URL:", err)
		return 1
	}

	q := u.Query()
	q.Set("search_path", schema+",public")
	u.RawQuery = q.Encode()

	dao, err = postgres.New(ctx, u.String(), postgres.WithPool(30, 10))
	if err != nil {
		fmt.Println("cannot connect:", err)
		return 1
	}
	defer dao.Close()

	if err := dao.Migrate(ctx); err != nil {
		fmt.Println("cannot migrate:", err)
		return 1
	}

	srv = httptest.NewServer(adshttp.NewRouter(adshttp.Usecases{
		CreateAd:  usecase.NewCreateAdFunc(dao),
		ImportAds: usecase.NewImportAdsFunc(dao),
		GetAd:     usecase.NewGetAdByIDFunc(dao, fakeUsers{}),
		ListAds:   usecase.NewListAdsFunc(dao),
		UpdateAd:  usecase.NewUpdateAdFunc(dao),
		DeleteAd:  usecase.NewDeleteAdFunc(dao),
		Ready:     dao.Ping,
	}))
	defer srv.Close()

	return m.Run()
}

// ---- helpers

func newUser() string { return uuid.NewString() }

func call(t *testing.T, method, path, user string, body any, headers ...string) (int, []byte, http.Header) {
	t.Helper()

	var reader *bytes.Reader

	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)

		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}

	req, err := http.NewRequest(method, srv.URL+path, reader)
	require.NoError(t, err)

	if user != "" {
		req.Header.Set("Authorization", user)
	}

	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var buf bytes.Buffer
	_, err = buf.ReadFrom(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, buf.Bytes(), resp.Header
}

func adBody(title string, priceCents int64) map[string]any {
	return map[string]any{"title": title, "price_cents": priceCents, "photo_url": "https://example.com/a.jpg"}
}

func countAds(t *testing.T, owner string) int {
	t.Helper()

	var n int

	require.NoError(t, dao.DB().QueryRow(`SELECT count(*) FROM ads WHERE user_id = $1::uuid`, owner).Scan(&n))

	return n
}

type listPage struct {
	Ads []struct {
		ID         int64  `json:"id"`
		Title      string `json:"title"`
		PriceCents int64  `json:"price_cents"`
	} `json:"ads"`
	NextCursor string `json:"next_cursor"`
}

// ---- quota

func TestQuotaHoldsUnderConcurrency(t *testing.T) {
	user := newUser()

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		created int
		refused int
	)

	for i := range 12 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			status, _, _ := call(t, http.MethodPost, "/ads", user, adBody(fmt.Sprintf("ad %d", i), 100))

			mu.Lock()
			defer mu.Unlock()

			switch status {
			case http.StatusCreated:
				created++
			case http.StatusTooManyRequests:
				refused++
			default:
				t.Errorf("unexpected status %d", status)
			}
		}()
	}

	wg.Wait()

	assert.Equal(t, 5, created, "exactly 5 ads may be published")
	assert.Equal(t, 7, refused)
	assert.Equal(t, 5, countAds(t, user))
}

func TestQuotaIgnoresImportsAndIsNotRefundedByDeletion(t *testing.T) {
	user := newUser()

	items := make([]map[string]any, 8)
	for i := range items {
		items[i] = adBody(fmt.Sprintf("imported %d", i), 100)
	}

	status, _, _ := call(t, http.MethodPost, "/ads/import", user, map[string]any{"ads": items})
	require.Equal(t, http.StatusCreated, status)

	var firstID int64

	for i := range 5 {
		status, body, _ := call(t, http.MethodPost, "/ads", user, adBody(fmt.Sprintf("manual %d", i), 100))
		require.Equal(t, http.StatusCreated, status, "the import must not use the quota")

		if i == 0 {
			var created struct{ ID int64 }

			require.NoError(t, json.Unmarshal(body, &created))

			firstID = created.ID
		}
	}

	status, _, _ = call(t, http.MethodDelete, fmt.Sprintf("/ads/%d", firstID), user, nil)
	require.Equal(t, http.StatusNoContent, status)

	status, body, headers := call(t, http.MethodPost, "/ads", user, adBody("one too many", 100))
	assert.Equal(t, http.StatusTooManyRequests, status, "deleting an ad must not give its quota back")
	assert.NotEmpty(t, headers.Get("Retry-After"))
	assert.Contains(t, string(body), "quota_exceeded")
}

// ---- bulk import

func TestImportIsAtomic(t *testing.T) {
	user := newUser()

	// The second ad breaks a database constraint (title too long): the use case does not validate, the database does.
	_, err := usecase.NewImportAdsFunc(dao)(context.Background(), usecase.ImportAdsRequest{
		OwnerID: model.UserID(user),
		Ads: []usecase.ImportAd{
			{Title: "fine", PriceCents: 1, PhotoURL: "https://example.com/a.jpg"},
			{Title: strings.Repeat("x", 101), PriceCents: 1, PhotoURL: "https://example.com/a.jpg"},
		},
	})

	require.Error(t, err)
	assert.Zero(t, countAds(t, user), "a failed import must leave nothing behind")
}

func TestImportReplayIsIdempotent(t *testing.T) {
	user := newUser()
	payload := map[string]any{"ads": []map[string]any{adBody("a", 1), adBody("b", 2), adBody("c", 3)}}

	status, first, _ := call(t, http.MethodPost, "/ads/import", user, payload, "Idempotency-Key", "k1")
	require.Equal(t, http.StatusCreated, status)

	status, replay, _ := call(t, http.MethodPost, "/ads/import", user, payload, "Idempotency-Key", "k1")
	require.Equal(t, http.StatusCreated, status)
	assert.JSONEq(t, string(first), string(replay))
	assert.Equal(t, 3, countAds(t, user), "the replay must not create the ads twice")

	status, _, _ = call(t, http.MethodPost, "/ads/import", user, map[string]any{"ads": []map[string]any{adBody("other", 9)}}, "Idempotency-Key", "k1")
	assert.Equal(t, http.StatusUnprocessableEntity, status, "same key, another payload")
}

func TestConcurrentImportsWithTheSameKeyCreateOnce(t *testing.T) {
	user := newUser()
	payload := map[string]any{"ads": []map[string]any{adBody("a", 1), adBody("b", 2)}}

	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		ids = map[string]bool{}
	)

	for range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			status, body, _ := call(t, http.MethodPost, "/ads/import", user, payload, "Idempotency-Key", "race")
			assert.Equal(t, http.StatusCreated, status)

			mu.Lock()
			ids[string(body)] = true
			mu.Unlock()
		}()
	}

	wg.Wait()

	assert.Len(t, ids, 1, "everybody gets the same answer")
	assert.Equal(t, 2, countAds(t, user))
}

func TestConcurrentCreationsWithTheSameKeyCreateOnce(t *testing.T) {
	user := newUser()

	var wg sync.WaitGroup

	for range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			status, _, _ := call(t, http.MethodPost, "/ads", user, adBody("once", 1), "Idempotency-Key", "same")
			assert.Equal(t, http.StatusCreated, status)
		}()
	}

	wg.Wait()

	assert.Equal(t, 1, countAds(t, user))
}

// ---- listing

func TestPaginationIsExactInEveryOrder(t *testing.T) {
	user := newUser()
	ctx := context.Background()

	// Duplicated prices and identical creation dates: ties must not make a page skip or repeat an ad.
	want := map[int64]bool{}

	for i := range 37 {
		id, err := dao.CreateAd(ctx, adsdao.CreateAdRequest{
			Title: fmt.Sprintf("ad %d", i), PriceCents: int64((i % 5) * 100), PhotoURL: "https://example.com/a.jpg", OwnerID: model.UserID(user),
		})
		require.NoError(t, err)

		want[int64(id)] = true
	}

	for _, sort := range []string{"newest", "price_asc", "price_desc"} {
		t.Run(sort, func(t *testing.T) {
			var (
				seen   = map[int64]bool{}
				prices []int64
				cursor string
				pages  int
			)

			for {
				path := fmt.Sprintf("/ads?user_id=%s&limit=5&sort=%s", user, sort)
				if cursor != "" {
					path += "&cursor=" + cursor
				}

				status, body, _ := call(t, http.MethodGet, path, "", nil)
				require.Equal(t, http.StatusOK, status, string(body))

				var page listPage

				require.NoError(t, json.Unmarshal(body, &page))

				for _, ad := range page.Ads {
					require.False(t, seen[ad.ID], "ad %d returned twice", ad.ID)

					seen[ad.ID] = true
					prices = append(prices, ad.PriceCents)
				}

				pages++

				if cursor = page.NextCursor; cursor == "" {
					break
				}

				require.Less(t, pages, 20, "the pagination does not end")
			}

			assert.Equal(t, want, seen, "every ad exactly once")
			assert.Equal(t, 8, pages)

			switch sort {
			case "price_asc":
				assert.IsNonDecreasing(t, prices)
			case "price_desc":
				assert.IsNonIncreasing(t, prices)
			}
		})
	}
}

func TestTitleSearchTreatsWildcardsAsText(t *testing.T) {
	user := newUser()

	for _, title := range []string{"100% cotton shirt", "1000 piece puzzle", "snake_case sign", "snakeXcase sign"} {
		status, _, _ := call(t, http.MethodPost, "/ads", user, adBody(title, 1))
		require.Equal(t, http.StatusCreated, status)
	}

	search := func(term string) []string {
		status, body, _ := call(t, http.MethodGet, "/ads?user_id="+user+"&title="+url.QueryEscape(term), "", nil)
		require.Equal(t, http.StatusOK, status)

		var page listPage

		require.NoError(t, json.Unmarshal(body, &page))

		var titles []string
		for _, ad := range page.Ads {
			titles = append(titles, ad.Title)
		}

		return titles
	}

	assert.Equal(t, []string{"100% cotton shirt"}, search("100%"), "% is not a wildcard")
	assert.Equal(t, []string{"snake_case sign"}, search("snake_case"), "_ is not a wildcard")
	assert.ElementsMatch(t, []string{"100% cotton shirt", "1000 piece puzzle"}, search("100"))
	assert.Len(t, search("SNAKE"), 2, "case insensitive")
}

// ---- ownership, update, soft delete

func TestUpdateAndDeleteAreRestrictedToTheOwner(t *testing.T) {
	owner, other := newUser(), newUser()

	status, body, _ := call(t, http.MethodPost, "/ads", owner, adBody("original", 1000))
	require.Equal(t, http.StatusCreated, status)

	var created struct{ ID int64 }

	require.NoError(t, json.Unmarshal(body, &created))

	path := fmt.Sprintf("/ads/%d", created.ID)

	status, _, _ = call(t, http.MethodPatch, path, other, map[string]any{"title": "hijacked"})
	assert.Equal(t, http.StatusNotFound, status)

	status, _, _ = call(t, http.MethodDelete, path, other, nil)
	assert.Equal(t, http.StatusNotFound, status)

	status, body, _ = call(t, http.MethodPatch, path, owner, map[string]any{"price": 12.5})
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, string(body), `"title":"original"`, "fields that are not sent stay as they were")
	assert.Contains(t, string(body), `"price_cents":1250`)

	status, body, _ = call(t, http.MethodGet, path, "", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, string(body), `"username":"nick-`, "the owner's nickname comes from the user service")

	status, _, _ = call(t, http.MethodDelete, path, owner, nil)
	assert.Equal(t, http.StatusNoContent, status)

	status, _, _ = call(t, http.MethodGet, path, "", nil)
	assert.Equal(t, http.StatusNotFound, status, "a deleted ad is hidden")

	var deletedAt sql.NullTime

	require.NoError(t, dao.DB().QueryRow(`SELECT deleted_at FROM ads WHERE id = $1`, created.ID).Scan(&deletedAt))
	assert.True(t, deletedAt.Valid, "but still there, for restoration and audit")

	status, _, _ = call(t, http.MethodGet, "/ads?user_id="+owner, "", nil)
	assert.Equal(t, http.StatusOK, status)
}

// ---- schema

func TestDatabaseRefusesWhatTheAPIWouldNeverWrite(t *testing.T) {
	_, err := dao.DB().Exec(`INSERT INTO ads (title, price_cents, photo_url, user_id) VALUES ('ok', -1, 'https://x.io/a', $1::uuid)`, newUser())
	assert.Error(t, err, "negative price")

	_, err = dao.DB().Exec(`INSERT INTO ads (title, price_cents, photo_url, user_id) VALUES ('', 1, 'https://x.io/a', $1::uuid)`, newUser())
	assert.Error(t, err, "empty title")
}

func TestPurgeRemovesExpiredRecordsOnly(t *testing.T) {
	user := newUser()
	ctx := context.Background()

	status, _, _ := call(t, http.MethodPost, "/ads", user, adBody("kept", 1))
	require.Equal(t, http.StatusCreated, status)

	// Everything recorded so far is "in the past" from the point of view of a purge run tomorrow.
	require.NoError(t, dao.PurgeOldRecords(ctx, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)))

	var publications int

	require.NoError(t, dao.DB().QueryRow(`SELECT count(*) FROM ad_publications WHERE user_id = $1::uuid`, user).Scan(&publications))
	assert.Equal(t, 1, publications, "a recent publication still counts for the quota")

	require.NoError(t, dao.PurgeOldRecords(ctx, time.Now().Add(time.Hour), time.Now().Add(time.Hour), time.Now().Add(time.Hour)))

	require.NoError(t, dao.DB().QueryRow(`SELECT count(*) FROM ad_publications WHERE user_id = $1::uuid`, user).Scan(&publications))
	assert.Zero(t, publications)
	assert.Equal(t, 1, countAds(t, user), "live ads are never purged")
}
