// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Autorización por roles (RBAC) del backend del plano de control (US-120, RF-27,
// ISO 27001). El contrato (12_Contratos_de_API §2/§3) exige authz por claims de
// rol: las LECTURAS requieren >= viewer; las MUTACIONES (compose/lifecycle/drain/
// evict/role) requieren >= operator.
//
// Modos de autenticación soportados:
//   - JWT HS256 (JWTSecret != nil): secreto compartido, entornos de desarrollo.
//   - JWT RS256 / OIDC (JWKSurl != ""): IdP externo, claves públicas vía JWKS
//     con caché TTL (5 min) y matching por kid para evitar fetches en caliente.
//   - Token legacy (Token != ""): bearer estático sin separación de roles.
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

// Roles del RBAC, en orden de privilegio creciente (RF-27).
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
		return 0 // desconocido: sin privilegios
	}
}

// scope es el nivel de rol mínimo que exige una ruta.
type scope int

const (
	scopeRead   scope = iota // lectura: requiere >= viewer
	scopeMutate              // mutación: requiere >= operator
)

func (s scope) minRank() int {
	if s == scopeMutate {
		return roleRank(RoleOperator)
	}
	return roleRank(RoleViewer)
}

// Claims es el subconjunto del JWT que usa el RBAC.
type Claims struct {
	Sub  string `json:"sub"`
	Role string `json:"role"`
	Exp  int64  `json:"exp"` // epoch seconds; OBLIGATORIO (exp=0 se rechaza)
}

// ctxKey transporta el sujeto autenticado hasta el audit log sin acoplar las
// firmas de los handlers.
type ctxKey int

const subjectKey ctxKey = 0

// subjectFromCtx devuelve el sujeto autenticado (o "" si no hubo JWT).
func subjectFromCtx(r *http.Request) string {
	if s, ok := r.Context().Value(subjectKey).(string); ok {
		return s
	}
	return ""
}

// parseJWTHS256 valida un JWT compacto firmado con HS256 y devuelve sus claims.
// Verifica: 3 segmentos, firma HMAC-SHA256 (comparación en tiempo constante),
// alg=HS256 en el header, expiración y rol conocido.
func parseJWTHS256(token string, secret []byte, now time.Time) (Claims, error) {
	var c Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return c, fmt.Errorf("jwt: formato inválido (se esperan 3 segmentos)")
	}

	// 1) Firma sobre "header.payload".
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

	// 2) Algoritmo del header (rechaza 'none' y asimétricos no soportados aquí).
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

	// 3) Claims: expiración + rol conocido.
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

// parseJWTRS256 valida un JWT compacto firmado con RS256 y devuelve sus claims.
// Verifica: 3 segmentos, alg=RS256 en el header, firma PKCS1v15-SHA256 con la
// clave pública proporcionada, expiración y rol conocido.
func parseJWTRS256(tokenStr string, pubKey *rsa.PublicKey, now time.Time) (Claims, error) {
	var c Claims
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return c, fmt.Errorf("jwt: formato inválido (se esperan 3 segmentos)")
	}

	// 1) Algoritmo del header (exige RS256; rechaza 'none', HS256 y otros).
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

	// 2) Firma sobre "header.payload" con RSA-PKCS1v15-SHA256.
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

	// 3) Claims: expiración + rol conocido.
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

// jwtKid extrae el campo kid del header de un JWT sin validar la firma.
// Devuelve "" si el header no contiene kid (no es un error; algunos IdPs lo omiten).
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

// JWKSet es la representación mínima de un JWKS endpoint (RFC 7517).
type JWKSet struct {
	Keys []jwk `json:"keys"`
}

// jwk es la representación mínima de un JSON Web Key RSA.
type jwk struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Kid string `json:"kid"` // key ID para matching con el header del JWT
	N   string `json:"n"`   // módulo RSA, base64url
	E   string `json:"e"`   // exponente RSA, base64url
}

// FetchJWKS obtiene el primer key RSA de uso "sig" desde el JWKS endpoint indicado
// y construye la *rsa.PublicKey correspondiente.
// Para matching por kid usa FetchJWKSByKid.
func FetchJWKS(ctx context.Context, url string) (*rsa.PublicKey, error) {
	return FetchJWKSByKid(ctx, url, "")
}

// FetchJWKSByKid obtiene la clave RSA que coincide con kid desde el JWKS endpoint.
// Si kid == "" devuelve la primera clave RSA de uso "sig" (comportamiento legacy).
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
		// Si se especificó kid, solo acepta la clave que coincide.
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

// jwksEntry es una entrada del caché JWKS: clave pública + tiempo de obtención.
type jwksEntry struct {
	key       *rsa.PublicKey
	fetchedAt time.Time
}

// JWKSCache almacena las claves públicas del IdP con TTL para evitar un fetch
// de red en cada request autenticado. Thread-safe.
// TTL por defecto: 5 minutos (suficiente para absorber rotación de claves OIDC).
type JWKSCache struct {
	mu      sync.Mutex
	entries map[string]jwksEntry // kid → entry; "" = clave sin kid
	ttl     time.Duration
}

// NewJWKSCache crea una caché con el TTL indicado (0 = 5 min).
func NewJWKSCache(ttl time.Duration) *JWKSCache {
	if ttl == 0 {
		ttl = 5 * time.Minute
	}
	return &JWKSCache{
		entries: make(map[string]jwksEntry),
		ttl:     ttl,
	}
}

// Get devuelve la clave pública para el kid indicado, revalidando del IdP si
// la entrada expiró o no existe. url es el JWKS endpoint del IdP.
func (c *JWKSCache) Get(ctx context.Context, url, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	if e, ok := c.entries[kid]; ok && time.Since(e.fetchedAt) < c.ttl {
		c.mu.Unlock()
		return e.key, nil
	}
	c.mu.Unlock()

	// Fetch fuera del lock para no bloquear otros goroutines durante la red.
	key, err := FetchJWKSByKid(ctx, url, kid)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.entries[kid] = jwksEntry{key: key, fetchedAt: time.Now()}
	c.mu.Unlock()
	return key, nil
}
