// SPDX-License-Identifier: MIT

package middleware

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"lanpaper/config"
	appmetrics "lanpaper/internal/metrics"
	"lanpaper/internal/observability"
	"lanpaper/storage"
)

// Admin sessions. A browser that signs in through the login form gets a random
// token in an HttpOnly cookie instead of a Basic-auth header. Basic auth cannot
// be used by installed PWAs: their standalone window has no password prompt.
// Scripts keep using Basic auth.
//
// Only SHA-256 digests of the tokens are stored, in memory and in the
// `sessions` table of data/wallpapers.db. The table holds digests and expiry
// times, so reading it does not reveal a usable token. Sessions survive a
// restart. Sessions from the earlier data/sessions.json file are imported once.
const (
	sessionCookieName = "lanpaper_session"
	sessionTTL        = 14 * 24 * time.Hour
	maxSessions       = 1000
	maxLoginBody      = 4 << 10
)

// hostSessionCookieName is the __Host- form used over HTTPS: the prefix pins
// the cookie to this exact host with Path=/ and no Domain, so a sibling
// service on the same machine cannot shadow it. Plain HTTP cannot carry the
// prefix (it requires Secure), which is why the legacy name stays and is
// still accepted on HTTPS until existing sessions expire.
const hostSessionCookieName = "__Host-" + sessionCookieName

// sessionDBPath and legacySessionsPath are variables so tests can point them at
// a temporary directory. sessionDB is opened by LoadSessions and used for every
// later write; it shares the wallpaper database file and therefore its single
// transactional area and its owner-only permissions.
var (
	sessionDBPath       = filepath.Join("data", "wallpapers.db")
	legacySessionsPath  = filepath.Join("data", "sessions.json")
	sessionDB           *storage.SQLiteWallpaperStore
	errSessionDBMissing = errors.New("session store is not open; LoadSessions must run first")
)

// SessionStore owns browser-session state. The package-level default remains a
// compatibility adapter for handlers not yet constructed through App.
type SessionStore struct {
	sync.Mutex
	expiry map[[sha256.Size]byte]sessionRecord
}

func NewSessionStore() *SessionStore {
	return &SessionStore{expiry: make(map[[sha256.Size]byte]sessionRecord)}
}

func (s *SessionStore) ActiveCount(now time.Time) int {
	s.Lock()
	defer s.Unlock()
	count := 0
	for _, record := range s.expiry {
		if now.Before(record.Expires) {
			count++
		}
	}
	return count
}

var sessionStore = NewSessionStore()

// DefaultSessionStore is the process runtime used by compatibility middleware
// and the single supported on-disk data root.
func DefaultSessionStore() *SessionStore { return sessionStore }

var errTooManySessions = errors.New("too many active sessions")

func tokenDigest(token string) [sha256.Size]byte {
	return sha256.Sum256([]byte(token))
}

type sessionRecord struct {
	ID         string
	CreatedAt  time.Time
	Expires    time.Time
	Credential string
}

// persistedSession is one session row, either from the `sessions` table or from
// the legacy data/sessions.json file. ID and CreatedAt were added after the
// original digest/expiry format; zero values are migrated on load without
// exposing the bearer token or collecting device information.
type persistedSession struct {
	ID         string `json:"id,omitempty"`
	Digest     string `json:"digest"` // hex SHA-256 of the token
	CreatedAt  int64  `json:"createdAt,omitempty"`
	Expires    int64  `json:"expires"`
	Credential string `json:"credential,omitempty"`
}

func randomSessionID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func validSessionID(id string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(id)
	return err == nil && len(raw) == 16
}

// LoadSessions restores sessions saved by an earlier run. Expired and malformed
// entries are dropped. A missing file means no sessions yet.
func LoadSessions() error {
	entries, imported, err := readPersistedSessions(context.Background())
	if err != nil {
		return err
	}
	now := time.Now()
	next := make(map[[sha256.Size]byte]sessionRecord)
	ids := make(map[string]bool)
	// The first run on the SQLite store writes the table and the import marker
	// even when there was nothing to import, so the legacy file is never read
	// again.
	changed := !imported
	credential := credentialFingerprint()
	for _, e := range entries {
		if e.Credential != "" && e.Credential != credential {
			changed = true
			continue
		}
		if e.Credential == "" {
			// One-time migration: pre-fingerprint sessions remain valid until the
			// first startup on this release, then become rotation-aware.
			changed = true
		}
		raw, err := hex.DecodeString(e.Digest)
		if err != nil || len(raw) != sha256.Size {
			changed = true
			continue
		}
		exp := time.Unix(e.Expires, 0)
		if !now.Before(exp) || len(next) >= maxSessions {
			changed = true
			continue
		}
		var digest [sha256.Size]byte
		copy(digest[:], raw)
		if _, duplicate := next[digest]; duplicate {
			changed = true
			continue
		}
		id := e.ID
		if !validSessionID(id) || ids[id] {
			id, err = randomSessionID()
			if err != nil {
				return err
			}
			changed = true
		}
		created := time.Unix(e.CreatedAt, 0)
		if e.CreatedAt <= 0 || created.After(exp) {
			created = exp.Add(-sessionTTL)
			changed = true
		}
		ids[id] = true
		next[digest] = sessionRecord{ID: id, CreatedAt: created, Expires: exp, Credential: credential}
	}

	sessionStore.Lock()
	defer sessionStore.Unlock()
	previous := sessionStore.expiry
	sessionStore.expiry = next
	if changed {
		if err := persistLocked(now); err != nil {
			sessionStore.expiry = previous
			return fmt.Errorf("normalize sessions: %w", err)
		}
	}
	return nil
}

// readPersistedSessions opens the session store and returns the saved rows. On
// the first run it imports data/sessions.json instead, if that file exists.
// imported reports whether the import has already happened.
//
// The store stays open even when the import fails. A damaged legacy file then
// costs the sessions in it, not the ability to sign in: the next save writes
// the import marker and the file is never read again.
func readPersistedSessions(ctx context.Context) (entries []persistedSession, imported bool, err error) {
	if sessionDB != nil {
		sessionDB.Close()
		sessionDB = nil
	}
	db, err := storage.OpenSQLiteWallpaperStore(ctx, sessionDBPath)
	if err != nil {
		return nil, false, fmt.Errorf("open session store: %w", err)
	}
	sessionDB = db
	imported, err = db.SessionsImported(ctx)
	if err != nil {
		return nil, false, err
	}
	if !imported {
		entries, err = readLegacySessions()
		return entries, false, err
	}
	rows, err := db.LoadSessions(ctx)
	if err != nil {
		return nil, true, fmt.Errorf("load sessions: %w", err)
	}
	for _, r := range rows {
		entries = append(entries, persistedSession{
			ID: r.ID, Digest: r.Digest, CreatedAt: r.CreatedAt, Expires: r.Expires, Credential: r.Credential,
		})
	}
	return entries, true, nil
}

// readLegacySessions parses the pre-SQLite data/sessions.json file. A missing
// file means there is nothing to import.
func readLegacySessions() ([]persistedSession, error) {
	data, err := os.ReadFile(legacySessionsPath)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []persistedSession
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("%s: %w", legacySessionsPath, err)
	}
	log.Printf("Imported sessions from %s into the SQLite store; the file is kept as a backup and no longer read.", legacySessionsPath)
	return entries, nil
}

// CloseSessions releases the session store after shutdown or in tests. Later
// session writes fail until LoadSessions opens the store again.
func CloseSessions() error {
	if sessionDB == nil {
		return nil
	}
	err := sessionDB.Close()
	sessionDB = nil
	return err
}

// persistSessions is replaceable in tests so disk failures can be injected
// deterministically. Production always points it at persistLocked. The caller
// holds sessionStore.Lock.
var persistSessions = persistLocked

// persistLocked replaces the `sessions` table with the live sessions in one
// transaction. The caller holds sessionStore.Lock.
func persistLocked(now time.Time) error {
	if sessionDB == nil {
		return errSessionDBMissing
	}
	rows := make([]storage.SessionRow, 0, len(sessionStore.expiry))
	for digest, record := range sessionStore.expiry {
		if now.Before(record.Expires) {
			rows = append(rows, storage.SessionRow{
				Digest: hex.EncodeToString(digest[:]), ID: record.ID, Credential: record.Credential,
				CreatedAt: record.CreatedAt.Unix(), Expires: record.Expires.Unix(),
			})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Digest < rows[j].Digest })
	if err := sessionDB.ReplaceSessions(context.Background(), rows); err != nil {
		appmetrics.PersistenceFailure()
		return err
	}
	return nil
}

// issueSession creates a session, saves it, and returns its token. If the save
// fails, the session is not created.
func issueSession(now time.Time) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := tokenDigest(token)

	sessionStore.Lock()
	defer sessionStore.Unlock()
	if len(sessionStore.expiry) >= maxSessions {
		for d, record := range sessionStore.expiry {
			if !now.Before(record.Expires) {
				delete(sessionStore.expiry, d)
			}
		}
		if len(sessionStore.expiry) >= maxSessions {
			return "", errTooManySessions
		}
	}
	id, err := randomSessionID()
	if err != nil {
		return "", err
	}
	sessionStore.expiry[digest] = sessionRecord{ID: id, CreatedAt: now, Expires: now.Add(sessionTTL), Credential: credentialFingerprint()}
	if err := persistSessions(now); err != nil {
		delete(sessionStore.expiry, digest)
		return "", err
	}
	return token, nil
}

// pruneExpiredSessions drops sessions past their expiry. It runs from the
// periodic cleaner and writes the table only when something expired, so an
// idle server does no session I/O.
func pruneExpiredSessions(now time.Time) error {
	sessionStore.Lock()
	defer sessionStore.Unlock()
	removed := 0
	for digest, record := range sessionStore.expiry {
		if !now.Before(record.Expires) {
			delete(sessionStore.expiry, digest)
			removed++
		}
	}
	if removed == 0 {
		return nil
	}
	return persistSessions(now)
}

// sessionCookieNames lists the cookie names a request may carry, most
// preferred first. HTTPS requests also read the pre-__Host- name so a session
// issued before the upgrade keeps working; plain HTTP keeps the single legacy
// name because the __Host- prefix requires the Secure attribute.
func sessionCookieNames(r *http.Request) []string {
	if IsHTTPS(r) {
		return []string{hostSessionCookieName, sessionCookieName}
	}
	return []string{sessionCookieName}
}

// sessionCookieValue returns the first session cookie value the request
// carries under any accepted name.
func sessionCookieValue(r *http.Request) (string, bool) {
	for _, name := range sessionCookieNames(r) {
		if c, err := r.Cookie(name); err == nil && c.Value != "" {
			return c.Value, true
		}
	}
	return "", false
}

// clearSessionCookies expires every accepted cookie name, so signing out on
// HTTPS clears both the __Host- cookie and any legacy one left from before
// the upgrade.
func clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	for _, name := range sessionCookieNames(r) {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   IsHTTPS(r),
			SameSite: http.SameSiteLaxMode,
		})
	}
}

// sessionValid reports whether the request carries a live session cookie.
func sessionValid(r *http.Request, now time.Time) bool {
	value, ok := sessionCookieValue(r)
	if !ok || len(value) > 128 {
		return false
	}
	digest := tokenDigest(value)
	sessionStore.Lock()
	defer sessionStore.Unlock()
	record, ok := sessionStore.expiry[digest]
	if !ok {
		return false
	}
	if !now.Before(record.Expires) {
		delete(sessionStore.expiry, digest)
		return false
	}
	return true
}

// revokeSession forgets the request's session only after the updated store is
// durably saved. If persistence fails, the in-memory entry is restored: the
// caller can report failure and the user can retry instead of receiving a
// false-success response whose revoked session returns after a restart.
func revokeSession(r *http.Request) error {
	value, ok := sessionCookieValue(r)
	if !ok {
		return nil // signing out without a session is idempotent
	}
	digest := tokenDigest(value)
	sessionStore.Lock()
	defer sessionStore.Unlock()
	record, exists := sessionStore.expiry[digest]
	if !exists {
		return nil
	}
	delete(sessionStore.expiry, digest)
	if err := persistSessions(time.Now()); err != nil {
		sessionStore.expiry[digest] = record
		return err
	}
	return nil
}

// revokeAllSessions removes every browser session as one durable operation.
// On persistence failure the complete previous map is restored, so no caller
// receives a false success and another device cannot regain access on restart.
func revokeAllSessions() error {
	sessionStore.Lock()
	defer sessionStore.Unlock()
	if len(sessionStore.expiry) == 0 {
		return nil
	}
	previous := sessionStore.expiry
	sessionStore.expiry = make(map[[sha256.Size]byte]sessionRecord)
	if err := persistSessions(time.Now()); err != nil {
		sessionStore.expiry = previous
		return err
	}
	return nil
}

// HasAdminSession reports whether the request is signed in with the login form.
func HasAdminSession(r *http.Request) bool {
	return sessionValid(r, time.Now())
}

// IsHTTPS reports whether the client reached Lanpaper over HTTPS, directly or
// through the trusted proxy.
func IsHTTPS(r *http.Request) bool {
	return r.TLS != nil || (config.IsTrustedProxy(r.RemoteAddr) && rightmostHeader(r.Header.Get("X-Forwarded-Proto")) == "https")
}

func sessionCookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieNames(r)[0],
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		// Secure only over HTTPS: a Secure cookie set over plain HTTP is dropped
		// by the browser, which would make the login loop on a LAN install.
		Secure:   IsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	}
}

// AdminPage serves the admin page to signed-in users and the login page to
// everyone else. The browser UI deliberately accepts sessions only, not Basic
// auth: browsers cache Basic credentials and provide no dependable way for a
// web page to forget them, which used to make the Sign out button immediately
// sign the user back in. Basic auth remains available on /api/* for scripts.
func AdminPage(admin, login http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if config.Current.DisableAuth {
			admin(w, r)
			return
		}
		if config.Current.AdminUser == "" || config.Current.AdminPasswordHash == "" {
			http.Error(w, "Admin credentials not configured", http.StatusServiceUnavailable)
			return
		}
		if !HasAdminSession(r) {
			login(w, r)
			return
		}
		admin(w, r)
	}
}

// HandleSession signs in (POST) and out (DELETE) with the login form.
func HandleSession(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		handleSessionLogin(w, r)
	case http.MethodDelete:
		if err := revokeSession(r); err != nil {
			log.Printf("Session: could not save sessions after sign-out: %v", err)
			http.Error(w, "Could not sign out; try again", http.StatusInternalServerError)
			return
		}
		clearSessionCookies(w, r)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// SessionInfo is the non-secret session lifecycle data returned to the panel.
// It deliberately contains no token digest, IP address or user agent.
type SessionInfo struct {
	ID        string `json:"id"`
	CreatedAt int64  `json:"createdAt"`
	Expires   int64  `json:"expires"`
	Current   bool   `json:"current"`
}

func listSessions(r *http.Request, now time.Time) []SessionInfo {
	var current [sha256.Size]byte
	hasCurrent := false
	if value, ok := sessionCookieValue(r); ok {
		current = tokenDigest(value)
		hasCurrent = true
	}
	sessionStore.Lock()
	defer sessionStore.Unlock()
	out := make([]SessionInfo, 0, len(sessionStore.expiry))
	for digest, record := range sessionStore.expiry {
		if !now.Before(record.Expires) {
			continue
		}
		out = append(out, SessionInfo{
			ID: record.ID, CreatedAt: record.CreatedAt.Unix(), Expires: record.Expires.Unix(),
			Current: hasCurrent && digest == current,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// HandleSessions lists or revokes browser sessions. Authentication is applied
// by the route wrapper; keeping this operation separate from DELETE
// /api/session prevents a request without a valid admin credential from
// observing or revoking other sessions.
func HandleSessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(listSessions(r, time.Now()))
	case http.MethodDelete:
		if err := revokeAllSessions(); err != nil {
			log.Printf("Session: could not save revoke-all operation: %v", err)
			http.Error(w, "Could not sign out all sessions; try again", http.StatusInternalServerError)
			return
		}
		clearSessionCookies(w, r)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, DELETE")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func handleSessionLogin(w http.ResponseWriter, r *http.Request) {
	if config.Current.DisableAuth || config.Current.AdminUser == "" || config.Current.AdminPasswordHash == "" {
		http.Error(w, "Login is not available", http.StatusServiceUnavailable)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		// TOTP is the six-digit second factor; empty while the account has
		// none enrolled, in which case it is ignored.
		TOTP string `json:"totp"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBody)).Decode(&body); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	switch result, retry := verifyAdminPassword(body.Username, body.Password, rateKey(r)); result {
	case authLocked:
		writeTooManyRequests(w, retry, "Too many failed login attempts")
		return
	case authOK:
		// Second factor, when enrolled: the password alone no longer opens
		// a session. A missing or wrong code shares the login brute-force
		// budget and is logged exactly like a wrong password.
		secret, enabled, totpErr := loadTOTPState()
		if totpErr != nil {
			log.Printf("Session: two-factor state unavailable: %v", totpErr)
			http.Error(w, "Could not sign in", http.StatusInternalServerError)
			return
		}
		if enabled {
			code := strings.TrimSpace(body.TOTP)
			if code == "" {
				w.Header().Set("X-Error-Code", "totp_required")
				http.Error(w, "Two-factor code required", http.StatusUnauthorized)
				return
			}
			key := rateKey(r)
			if locked, retry := budgetExhausted("authfail", key, authMaxFailures, authFailWindow); locked {
				writeTooManyRequests(w, retry, "Too many failed login attempts")
				return
			}
			if !VerifyTOTPCode(secret, code, time.Now()) {
				appmetrics.AuthFailure("totp")
				if n := recordEvent("authfail", key, authFailWindow); n >= authMaxFailures {
					appmetrics.AuthLockout()
					observability.Event(slog.LevelWarn, "auth_lockout", "client locked out after failed login attempts", "client", key, "failures", n)
				} else {
					observability.Event(slog.LevelWarn, "auth_failure", "two-factor code rejected", "client", key, "stage", "totp")
				}
				w.Header().Set("X-Error-Code", "totp_invalid")
				http.Error(w, "Invalid two-factor code", http.StatusUnauthorized)
				return
			}
		}
	case authBusy:
		writeAuthBusy(w)
		return
	default:
		http.Error(w, "Invalid username or password", http.StatusUnauthorized)
		return
	}
	token, err := issueSession(time.Now())
	if err != nil {
		if errors.Is(err, errTooManySessions) {
			http.Error(w, "Too many active sessions; try again later", http.StatusServiceUnavailable)
			return
		}
		log.Printf("Session: could not create a session: %v", err)
		http.Error(w, "Could not sign in", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, sessionCookie(r, token, int(sessionTTL.Seconds())))
	w.WriteHeader(http.StatusNoContent)
}
