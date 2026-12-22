// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Role-based authorization (RBAC) of the control-plane backend (US-120, RF-27,
// ISO 27001). The contract (12_Contratos_de_API §2/§3) requires authz by role
// claims: READS require >= viewer; MUTATIONS (compose/lifecycle/drain/evict/role)
// require >= operator.
//
// Supported authentication modes:
//   - JWT HS256 (JWTSecret != nil): shared secret, development environments.
//   - JWT RS256 / OIDC (JWKSurl != ""): external IdP, public keys via JWKS with a
//     TTL cache (5 min) and matching by kid to avoid fetches on the hot path.
//   - Legacy token (Token != ""): static bearer token without role separation.
package backend

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// RBAC roles, in increasing order of privilege (RF-27).
const (
	RoleViewer   = "viewer"
	RoleOperator = "operator"
	RoleAdmin    = "admin"
)

func roleRank(role string) int {
	switch role {
	case RoleViewer:
		return 1
	case RoleOperator:
		return 2
	case RoleAdmin:
		return 3
	default:
		return 0 // unknown: no privileges
	}
}

// scope is the minimum role level a route requires.
type scope int

const (
	scopeRead   scope = iota // read: requires >= viewer
	scopeMutate              // mutation: requires >= operator
)

func (s scope) minRank() int {
	if s == scopeMutate {
		return roleRank(RoleOperator)
	}
	return roleRank(RoleViewer)
}

// Claims is the subset of the JWT used by the RBAC.
type Claims struct {
	Sub  string `json:"sub"`
	Role string `json:"role"`
	Exp  int64  `json:"exp"` // epoch seconds; REQUIRED (exp=0 is rejected)
}

// ctxKey carries the authenticated subject to the audit log without coupling
// the handler signatures.
type ctxKey int

const subjectKey ctxKey = 0

// subjectFromCtx returns the authenticated subject (or "" if there was no JWT).
func subjectFromCtx(r *http.Request) string {
	if s, ok := r.Context().Value(subjectKey).(string); ok {
		return s
	}
	return ""
}

// parseJWTHS256 validates a compact JWT signed with HS256 and returns its claims.
// Checks: 3 segments, HMAC-SHA256 signature (constant-time comparison),
// alg=HS256 in the header, expiration and a known role.
func parseJWTHS256(token string, secret []byte, now time.Time) (Claims, error) {
	var c Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return c, fmt.Errorf("jwt: formato inválido (se esperan 3 segmentos)")
	}

	// 1) Signature over "header.payload".
	signing := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signing))
	want := mac.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return c, fmt.Errorf("jwt: firma no decodificable")
	}
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return c, fmt.Errorf("jwt: firma inválida")
	}

	// 2) Header algorithm (rejects 'none' and asymmetric algorithms not supported here).
	hdrRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return c, fmt.Errorf("jwt: header no decodificable")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(hdrRaw, &hdr); err != nil {
		return c, fmt.Errorf("jwt: header inválido")
	}
	if hdr.Alg != "HS256" {
		return c, fmt.Errorf("jwt: alg %q no soportado (se exige HS256)", hdr.Alg)
	}

	// 3) Claims: expiration + known role.
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, fmt.Errorf("jwt: payload no decodificable")
	}
	if err := json.Unmarshal(payload, &c); err != nil {
		return c, fmt.Errorf("jwt: claims inválidos")
	}
	if c.Exp == 0 {
		return c, fmt.Errorf("jwt: falta 'exp' (no se aceptan tokens sin expiración)")
	}
	if now.Unix() >= c.Exp {
		return c, fmt.Errorf("jwt: token expirado")
	}
	if roleRank(c.Role) == 0 {
		return c, fmt.Errorf("jwt: rol desconocido %q", c.Role)
	}
	return c, nil
}

// parseJWTRS256 validates a compact JWT signed with RS256 and returns its claims.
// Checks: 3 segments, alg=RS256 in the header, PKCS1v15-SHA256 signature with the
// provided public key, expiration and a known role.
func parseJWTRS256(tokenStr string, pubKey *rsa.PublicKey, now time.Time) (Claims, error) {
	var c Claims
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return c, fmt.Errorf("jwt: formato inválido (se esperan 3 segmentos)")
	}

	// 1) Header algorithm (requires RS256; rejects 'none', HS256 and others).
	hdrRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return c, fmt.Errorf("jwt: header no decodificable")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(hdrRaw, &hdr); err != nil {
		return c, fmt.Errorf("jwt: header inválido")
	}
	if hdr.Alg != "RS256" {
		return c, fmt.Errorf("jwt: alg %q no soportado (se exige RS256)", hdr.Alg)
	}

	// 2) Signature over "header.payload" with RSA-PKCS1v15-SHA256.
	signing := parts[0] + "." + parts[1]
	h := sha256.New()
	h.Write([]byte(signing))
	digest := h.Sum(nil)

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return c, fmt.Errorf("jwt: firma no decodificable")
	}
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, digest, sigBytes); err != nil {
		return c, fmt.Errorf("jwt: firma inválida")
	}

	// 3) Claims: expiration + known role.
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, fmt.Errorf("jwt: payload no decodificable")
	}
	if err := json.Unmarshal(payload, &c); err != nil {
		return c, fmt.Errorf("jwt: claims inválidos")
	}
	if c.Exp == 0 {
		return c, fmt.Errorf("jwt: falta 'exp' (no se aceptan tokens sin expiración)")
	}
	if now.Unix() >= c.Exp {
		return c, fmt.Errorf("jwt: token expirado")
	}
	if roleRank(c.Role) == 0 {
		return c, fmt.Errorf("jwt: rol desconocido %q", c.Role)
	}
	return c, nil
}

// jwtKid extracts the kid field from a JWT's header without validating the
// signature. Returns "" if the header has no kid (not an error; some IdPs omit it).
func jwtKid(token string) string {
	parts := strings.SplitN(token, ".", 3)
	if len(parts) < 2 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return ""
	}
	var hdr struct {
		Kid string `json:"kid"`
	}
	_ = json.Unmarshal(raw, &hdr)
	return hdr.Kid
}

// JWKSet is the minimal representation of a JWKS endpoint (RFC 7517).
type JWKSet struct {
	Keys []jwk `json:"keys"`
}

// jwk is the minimal representation of an RSA JSON Web Key.
type jwk struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Kid string `json:"kid"` // key ID for matching against the JWT header
	N   string `json:"n"`   // RSA modulus, base64url
	E   string `json:"e"`   // RSA exponent, base64url
}

// FetchJWKS gets the first RSA key with use "sig" from the indicated JWKS endpoint
// and builds the corresponding *rsa.PublicKey.
// For matching by kid use FetchJWKSByKid.
func FetchJWKS(ctx context.Context, url string) (*rsa.PublicKey, error) {
	return FetchJWKSByKid(ctx, url, "")
}

// FetchJWKSByKid gets the RSA key that matches kid from the JWKS endpoint.
// If kid == "" it returns the first RSA key with use "sig" (legacy behavior).
func FetchJWKSByKid(ctx context.Context, url, kid string) (*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("jwks: creando request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("jwks: GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks: status inesperado %d desde %s", resp.StatusCode, url)
	}

	var ks JWKSet
	if err := json.NewDecoder(resp.Body).Decode(&ks); err != nil {
		return nil, fmt.Errorf("jwks: decodificando JSON: %w", err)
	}

	for _, k := range ks.Keys {
		if k.Kty != "RSA" {
			continue
		}
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		// If a kid was specified, it accepts only the matching key.
		if kid != "" && k.Kid != "" && k.Kid != kid {
			continue
		}
		nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, fmt.Errorf("jwks: decodificando n: %w", err)
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, fmt.Errorf("jwks: decodificando e: %w", err)
		}
		n := new(big.Int).SetBytes(nBytes)
		e := int(new(big.Int).SetBytes(eBytes).Int64())
		pub := &rsa.PublicKey{N: n, E: e}
		return pub, nil
	}
	return nil, fmt.Errorf("jwks: no se encontró key RSA%s en %s", kidSuffix(kid), url)
}

func kidSuffix(kid string) string {
	if kid != "" {
		return " con kid=" + kid
	}
	return ""
}

// jwksEntry is an entry in the JWKS cache: public key + fetch time.
type jwksEntry struct {
	key       *rsa.PublicKey
	fetchedAt time.Time
}

// JWKSCache stores the IdP's public keys with a TTL to avoid a network fetch on
// every authenticated request. Thread-safe.
// Default TTL: 5 minutes (enough to absorb OIDC key rotation).
type JWKSCache struct {
	mu      sync.Mutex
	entries map[string]jwksEntry // kid → entry; "" = key without kid
	ttl     time.Duration
}

// NewJWKSCache creates a cache with the indicated TTL (0 = 5 min).
func NewJWKSCache(ttl time.Duration) *JWKSCache {
	if ttl == 0 {
		ttl = 5 * time.Minute
	}
	return &JWKSCache{
		entries: make(map[string]jwksEntry),
		ttl:     ttl,
	}
}

// Get returns the public key for the indicated kid, revalidating from the IdP if
// the entry expired or does not exist. url is the IdP's JWKS endpoint.
func (c *JWKSCache) Get(ctx context.Context, url, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	if e, ok := c.entries[kid]; ok && time.Since(e.fetchedAt) < c.ttl {
		c.mu.Unlock()
		return e.key, nil
	}
	c.mu.Unlock()

	// Fetch outside the lock so other goroutines are not blocked during the network call.
	key, err := FetchJWKSByKid(ctx, url, kid)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.entries[kid] = jwksEntry{key: key, fetchedAt: time.Now()}
	c.mu.Unlock()
	return key, nil
}
