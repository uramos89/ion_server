// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Tests for JWKSCache, FetchJWKSByKid and jwtKid (US-120, S17-002).
package backend

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// mintRS256WithKid generates an RS256 JWT with a kid in the header.
func mintRS256WithKid(t *testing.T, priv *rsa.PrivateKey, kid, sub, role string, exp time.Time) string {
	t.Helper()
	hdrMap := map[string]string{"alg": "RS256", "typ": "JWT"}
	if kid != "" {
		hdrMap["kid"] = kid
	}
	hdrJSON, _ := json.Marshal(hdrMap)
	hdr := base64.RawURLEncoding.EncodeToString(hdrJSON)
	pl, _ := json.Marshal(map[string]any{"sub": sub, "role": role, "exp": exp.Unix()})
	payload := base64.RawURLEncoding.EncodeToString(pl)
	signing := hdr + "." + payload
	h := sha256.New()
	h.Write([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, h.Sum(nil))
	if err != nil {
		t.Fatalf("mintRS256WithKid: %v", err)
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// TestJwtKid verifies that jwtKid correctly extracts the kid field from the JWT header.
func TestJwtKid(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	tok := mintRS256WithKid(t, priv, "key-001", "alice", RoleViewer, time.Now().Add(time.Hour))
	kid := jwtKid(tok)
	if kid != "key-001" {
		t.Fatalf("jwtKid: got %q want %q", kid, "key-001")
	}
}

// TestJwtKidMissing verifies that jwtKid returns "" when there is no kid in the header.
func TestJwtKidMissing(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	tok := mintRS256(t, priv, "alice", RoleViewer, time.Now().Add(time.Hour))
	kid := jwtKid(tok)
	if kid != "" {
		t.Fatalf("jwtKid sin kid: got %q want %q", kid, "")
	}
}

// buildJWKS builds a JWKS JSON with the given keys and their kids.
func buildJWKS(keys []struct {
	pub *rsa.PublicKey
	kid string
}) map[string]any {
	var ks []map[string]any
	for _, k := range keys {
		entry := map[string]any{
			"kty": "RSA",
			"use": "sig",
			"n":   base64.RawURLEncoding.EncodeToString(k.pub.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.pub.E)).Bytes()),
		}
		if k.kid != "" {
			entry["kid"] = k.kid
		}
		ks = append(ks, entry)
	}
	return map[string]any{"keys": ks}
}

// TestFetchJWKSByKid verifies that FetchJWKSByKid returns the correct key
// when the JWKS has multiple keys with distinct kids.
func TestFetchJWKSByKid(t *testing.T) {
	priv1, _ := rsa.GenerateKey(rand.Reader, 2048)
	priv2, _ := rsa.GenerateKey(rand.Reader, 2048)

	jwks := buildJWKS([]struct {
		pub *rsa.PublicKey
		kid string
	}{
		{pub: &priv1.PublicKey, kid: "key-001"},
		{pub: &priv2.PublicKey, kid: "key-002"},
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	defer srv.Close()

	got, err := FetchJWKSByKid(context.Background(), srv.URL, "key-002")
	if err != nil {
		t.Fatalf("FetchJWKSByKid: %v", err)
	}
	if got.N.Cmp(priv2.PublicKey.N) != 0 {
		t.Fatal("FetchJWKSByKid: devolvió la clave incorrecta (N no coincide con key-002)")
	}
}

// TestFetchJWKSByKidNotFound verifies that FetchJWKSByKid returns an error when
// no key has the requested kid.
func TestFetchJWKSByKidNotFound(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwks := buildJWKS([]struct {
		pub *rsa.PublicKey
		kid string
	}{{pub: &priv.PublicKey, kid: "key-001"}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	defer srv.Close()

	if _, err := FetchJWKSByKid(context.Background(), srv.URL, "key-999"); err == nil {
		t.Fatal("se esperaba error cuando kid no existe en el JWKS")
	}
}

// TestJWKSCacheGet verifies that JWKSCache.Get() does not make two consecutive fetches
// when the entry has not expired (cache hit).
func TestJWKSCacheGet(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwks := buildJWKS([]struct {
		pub *rsa.PublicKey
		kid string
	}{{pub: &priv.PublicKey, kid: "k1"}})

	var fetchCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetchCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	defer srv.Close()

	cache := NewJWKSCache(5 * time.Minute) // long TTL → second call uses the cache

	key1, err := cache.Get(context.Background(), srv.URL, "k1")
	if err != nil {
		t.Fatalf("primera Get: %v", err)
	}
	key2, err := cache.Get(context.Background(), srv.URL, "k1")
	if err != nil {
		t.Fatalf("segunda Get: %v", err)
	}

	if key1 != key2 {
		t.Fatal("JWKSCache: la segunda llamada debería devolver el mismo puntero (cache hit)")
	}
	if fetchCount.Load() != 1 {
		t.Fatalf("JWKSCache: se esperaba 1 fetch, got %d", fetchCount.Load())
	}
}

// TestJWKSCacheTTLExpiry verifies that JWKSCache performs a new fetch after the TTL.
func TestJWKSCacheTTLExpiry(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwks := buildJWKS([]struct {
		pub *rsa.PublicKey
		kid string
	}{{pub: &priv.PublicKey, kid: "k1"}})

	var fetchCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetchCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	defer srv.Close()

	cache := NewJWKSCache(10 * time.Millisecond) // very short TTL for the test

	if _, err := cache.Get(context.Background(), srv.URL, "k1"); err != nil {
		t.Fatalf("primera Get: %v", err)
	}
	time.Sleep(20 * time.Millisecond) // wait for the TTL to expire
	if _, err := cache.Get(context.Background(), srv.URL, "k1"); err != nil {
		t.Fatalf("segunda Get tras expiración: %v", err)
	}

	if fetchCount.Load() != 2 {
		t.Fatalf("JWKSCache expiración: se esperaban 2 fetches, got %d", fetchCount.Load())
	}
}
