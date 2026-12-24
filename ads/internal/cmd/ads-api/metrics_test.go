package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewRegistryExposesRuntimeAndPoolMetrics(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)

	defer db.Close()

	families, err := newRegistry(db).Gather()
	require.NoError(t, err)

	names := map[string]bool{}
	for _, family := range families {
		names[family.GetName()] = true
	}

	assert.True(t, names["go_goroutines"], "Go runtime")
	assert.True(t, names["go_sql_open_connections"], "database pool")
}

func TestServeMetrics(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)

	defer db.Close()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	addr := l.Addr().String()
	require.NoError(t, l.Close())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		serveMetrics(ctx, addr, newRegistry(db))
		close(done)
	}()

	var body []byte

	require.Eventually(t, func() bool {
		resp, err := http.Get("http://" + addr + "/metrics")
		if err != nil {
			return false
		}
		defer resp.Body.Close()

		body, _ = io.ReadAll(resp.Body)

		return resp.StatusCode == http.StatusOK
	}, 5*time.Second, 20*time.Millisecond)

	assert.Contains(t, string(body), "go_goroutines")

	cancel()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the metrics server did not stop with its context")
	}
}

func TestServeMetricsDisabledWithoutAddress(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)

	defer db.Close()

	done := make(chan struct{})

	go func() {
		serveMetrics(context.Background(), "", newRegistry(db))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("an empty address must disable the endpoint")
	}
}

func TestServeMetricsReturnsWhenTheAddressIsTaken(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)

	defer db.Close()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer l.Close()

	done := make(chan struct{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		serveMetrics(ctx, l.Addr().String(), newRegistry(db))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("serveMetrics must give up when it cannot listen")
	}
}
