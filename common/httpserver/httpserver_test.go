package httpserver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func freeAddr(t *testing.T) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	addr := l.Addr().String()
	require.NoError(t, l.Close())

	return addr
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusNoContent) })
}

// start runs the server and returns a function that stops it and returns its result.
func start(t *testing.T, addr string, opts ...Option) (stop func() error) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() { done <- Run(ctx, addr, okHandler(), opts...) }()

	return func() error {
		cancel()

		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("the server did not shut down")

			return nil
		}
	}
}

// get calls the server until it answers, and returns the status code and the TLS version it was served with (0 without TLS).
func get(t *testing.T, client *http.Client, url string) (status int, tlsVersion uint16) {
	t.Helper()

	var lastErr error

	require.Eventually(t, func() bool {
		resp, err := client.Get(url)
		if err != nil {
			lastErr = err

			return false
		}
		defer resp.Body.Close()

		status = resp.StatusCode
		if resp.TLS != nil {
			tlsVersion = resp.TLS.Version
		}

		return true
	}, 5*time.Second, 20*time.Millisecond, "the server never answered: %v", lastErr)

	return status, tlsVersion
}

func TestRunServesAndShutsDownGracefully(t *testing.T) {
	addr := freeAddr(t)
	stop := start(t, addr)

	status, _ := get(t, http.DefaultClient, "http://"+addr)
	assert.Equal(t, http.StatusNoContent, status)

	assert.NoError(t, stop())
}

func TestRunFailsWhenTheAddressIsTaken(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer l.Close()

	err = Run(context.Background(), l.Addr().String(), okHandler())

	assert.ErrorContains(t, err, "unable to serve")
}

func TestRunServesTLS(t *testing.T) {
	certFile, keyFile := selfSignedCertificate(t)
	addr := freeAddr(t)
	stop := start(t, addr, WithTLS(certFile, keyFile))

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // a self-signed certificate made for this test
	status, version := get(t, client, "https://"+addr)

	assert.Equal(t, http.StatusNoContent, status)
	assert.GreaterOrEqual(t, int(version), int(tls.VersionTLS12))
	assert.NoError(t, stop())
}

func selfSignedCertificate(t *testing.T) (certFile, keyFile string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)

	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")

	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))

	return certFile, keyFile
}
