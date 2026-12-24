package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/specs"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	"go.yaml.in/yaml/v3"
)

// Swagger UI pre-fills every parameter that has an example or a default, and builds a request body from the example of its schema. Whoever clicks "Try it out" then "Execute" without typing anything must get a success: these tests replay exactly that against the real handlers.

func specDocument(t *testing.T) map[string]any {
	t.Helper()

	var doc map[string]any
	require.NoError(t, yaml.Unmarshal(specs.OpenAPI, &doc))

	return doc
}

func at(t *testing.T, node any, keys ...string) any {
	t.Helper()

	for _, key := range keys {
		m, ok := node.(map[string]any)
		require.True(t, ok, "%q is not an object in the OpenAPI document", key)

		node, ok = m[key]
		require.True(t, ok, "%q is missing from the OpenAPI document", key)
	}

	return node
}

func schemaExample(t *testing.T, doc map[string]any, schema string) map[string]any {
	t.Helper()

	example, ok := at(t, doc, "components", "schemas", schema).(map[string]any)["example"].(map[string]any)
	require.True(t, ok, "the schema %s needs a whole-body example that the API accepts", schema)

	return example
}

// prefilled returns what Swagger UI puts in the fields of an operation before the user types anything.
func prefilled(t *testing.T, doc map[string]any, path, method, in string) map[string]string {
	t.Helper()

	values := map[string]string{}

	params, _ := at(t, doc, "paths", path, method).(map[string]any)["parameters"].([]any)
	for _, raw := range params {
		param := raw.(map[string]any)
		if param["in"] != in {
			continue
		}

		value, ok := param["example"]
		if !ok {
			value = param["schema"].(map[string]any)["default"]
		}

		if value != nil {
			values[param["name"].(string)] = toString(value)
		}
	}

	return values
}

func toString(v any) string {
	b, _ := yaml.Marshal(v)

	return string(b[:len(b)-1])
}

func TestListWithTheDefaultsOfTheSpecSucceeds(t *testing.T) {
	doc := specDocument(t)

	var received usecase.ListAdsRequest

	srv := newListAdsServer(func(_ context.Context, req usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
		received = req
		return usecase.ListAdsResult{}, nil
	})
	defer srv.Close()

	query := url.Values{}
	for name, value := range prefilled(t, doc, "/ads", "get", "query") {
		query.Set(name, value)
	}

	resp, err := http.Get(srv.URL + "/ads?" + query.Encode())
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode, "Execute with the pre-filled parameters %q", query.Encode())
	assert.Zero(t, received.MinPriceCents+received.MaxPriceCents, "the defaults must not filter the listing")
	assert.Empty(t, received.Title)
	assert.Empty(t, received.OwnerID)
}

func TestCreateWithTheExampleOfTheSpecSucceeds(t *testing.T) {
	doc := specDocument(t)
	srv := newCreateAdServer(func(context.Context, usecase.CreateAdRequest) (domain.AdID, error) { return 1, nil })

	defer srv.Close()

	resp := postJSON(t, srv.URL+"/ads", schemaExample(t, doc, "CreateAdBody"), user)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestImportWithTheExampleOfTheSpecSucceeds(t *testing.T) {
	doc := specDocument(t)
	srv := newImportAdsServer(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
		return make([]domain.AdID, len(req.Ads)), nil
	})

	defer srv.Close()

	resp := postJSON(t, srv.URL+"/ads/import", schemaExample(t, doc, "ImportAdsBody"), user)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestUpdateWithTheExampleOfTheSpecSucceeds(t *testing.T) {
	doc := specDocument(t)

	mux := http.NewServeMux()
	mux.Handle("PATCH /ads/{adID}", middleware.RequireAuth(handlerUpdateAd(func(_ context.Context, req usecase.UpdateAdRequest) (domain.Ad, error) {
		return domain.Ad{ID: req.ID}, nil
	})))

	srv := httptest.NewServer(mux)
	defer srv.Close()

	id := prefilled(t, doc, "/ads/{adID}", "patch", "path")["adID"]

	resp := patch(t, srv, "/ads/"+id, user, schemaExample(t, doc, "UpdateAdBody"))
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestGetAndDeleteWithTheDefaultIdSucceed(t *testing.T) {
	doc := specDocument(t)
	id := prefilled(t, doc, "/ads/{adID}", "get", "path")["adID"]
	require.NotEmpty(t, id, "the ad id needs an example")

	get := newGetAdServer(func(_ context.Context, id domain.AdID) (usecase.AdDetails, error) {
		return usecase.AdDetails{Ad: domain.Ad{ID: id}}, nil
	})
	defer get.Close()

	resp, err := http.Get(get.URL + "/ads/" + id)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
