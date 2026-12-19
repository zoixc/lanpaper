// SPDX-License-Identifier: MIT

package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"lanpaper/config"
	appmetrics "lanpaper/internal/metrics"
	"lanpaper/internal/observability"
)

// Optional two-factor sign-in (TOTP, RFC 6238 with HMAC-SHA1 and six digits,
// RFC 4226 truncation). The shared secret lives in the `meta` table of
// data/wallpapers.db next to the sessions it protects — unlike a password it
// cannot be stored as a digest, because the server must compute the expected
// code — so the file's owner-only permissions are its protection at rest.
//
// The second factor gates the browser sign-in form only. HTTP Basic scripts
// keep single-factor authentication: they cannot enter a one-time code
// interactively, and the API already treats them as non-browser clients.
// Wrong codes share the login brute-force budget, so guessing one costs the
// same as guessing the password.
const (
	totpStep       = 30 * time.Second
	totpDigits     = 6
	totpSecretSize = 20 // 160 bits, the size RFC 4226 recommends
	totpWindow     = 1  // accept the previous, current and next step
)

const (
	totpSecretKey  = "totp_secret"
	totpEnabledKey = "totp_enabled"
)

// errTOTPStorage reports use of the two-factor store before LoadSessions
// opened it; the caller answers 503 instead of pretending enrolment worked.
var errTOTPStorage = errors.New("two-factor store is not open; LoadSessions must run first")

// base32NoPadding is the shared-secret alphabet of authenticator apps: RFC
// 4648 without the trailing "=" fill.
var base32NoPadding = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret returns a fresh 160-bit shared secret as base32 text.
func GenerateTOTPSecret() (string, error) {
	raw := make([]byte, totpSecretSize)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base32NoPadding.EncodeToString(raw), nil
}

// totpCounter slices the clock into the 30-second steps of RFC 6238. The
// step is a time.Duration (nanoseconds), so it is converted to seconds here:
// Unix time counts seconds too.
func totpCounter(now time.Time) int64 {
	return now.Unix() / int64(totpStep/time.Second)
}

// totpCodeAt computes the six-digit code of one counter step.
func totpCodeAt(secret string, counter int64) (string, error) {
	key, err := base32NoPadding.DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(key) == 0 {
		return "", errors.New("invalid shared secret")
	}
	mac := hmac.New(sha1.New, key)
	var buf [8]byte
	for i := 7; i >= 0; i-- {
		buf[i] = byte(counter)
		counter >>= 8
	}
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	if int(offset)+4 > len(sum) {
		return "", errors.New("invalid mac truncation")
	}
	value := uint32(sum[offset])&0x7f<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])
	return fmt.Sprintf("%0*d", totpDigits, value%1000000), nil
}

// VerifyTOTPCode reports whether code is valid for secret at now, accepting
// the neighbouring steps to tolerate clock drift. Every candidate is always
// evaluated and compared in constant time, so neither the position of a match
// nor a near-miss digit is observable from timing.
func VerifyTOTPCode(secret, code string, now time.Time) bool {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != totpDigits {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	base := totpCounter(now)
	matched := false
	for step := int64(-totpWindow); step <= totpWindow; step++ {
		expect, err := totpCodeAt(secret, base+step)
		if err != nil {
			return false
		}
		if subtle.ConstantTimeCompare([]byte(expect), []byte(code)) == 1 {
			matched = true
		}
	}
	return matched
}

// loadTOTPState reads the stored secret and whether it has been confirmed.
// An empty secret with enabled=false is the state of a fresh installation.
func loadTOTPState() (secret string, enabled bool, err error) {
	if sessionDB == nil {
		return "", false, errTOTPStorage
	}
	ctx := context.Background()
	secret, found, err := sessionDB.MetaValue(ctx, totpSecretKey)
	if err != nil {
		return "", false, err
	}
	if !found {
		return "", false, nil
	}
	flag, found, err := sessionDB.MetaValue(ctx, totpEnabledKey)
	if err != nil {
		return "", false, err
	}
	return secret, found && flag == "1", nil
}

// storePendingTOTPSecret saves a freshly generated secret in the unconfirmed
// state: enrolment only becomes active once a code proves the app can
// generate them.
func storePendingTOTPSecret(secret string) error {
	if sessionDB == nil {
		return errTOTPStorage
	}
	ctx := context.Background()
	if err := sessionDB.SetMetaValue(ctx, totpSecretKey, secret); err != nil {
		return err
	}
	return sessionDB.DeleteMetaValue(ctx, totpEnabledKey)
}

// enableTOTP marks the stored secret as active.
func enableTOTP() error {
	if sessionDB == nil {
		return errTOTPStorage
	}
	return sessionDB.SetMetaValue(context.Background(), totpEnabledKey, "1")
}

// disableTOTP removes the secret and its flag: the next enrolment starts
// from a new secret, so a disabled second factor cannot be re-enabled with
// the old authenticator entry.
func disableTOTP() error {
	if sessionDB == nil {
		return errTOTPStorage
	}
	ctx := context.Background()
	if err := sessionDB.DeleteMetaValue(ctx, totpSecretKey); err != nil {
		return err
	}
	return sessionDB.DeleteMetaValue(ctx, totpEnabledKey)
}

// totpURI builds the otpauth:// provisioning URI an authenticator app scans.
func totpURI(secret string) string {
	user := config.Current.AdminUser
	if user == "" {
		user = "admin"
	}
	u := &url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + "Lanpaper:" + user}
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", "Lanpaper")
	q.Set("digits", fmt.Sprintf("%d", totpDigits))
	q.Set("period", fmt.Sprintf("%d", int64(totpStep/time.Second)))
	u.RawQuery = q.Encode()
	return u.String()
}

// HandleTOTP manages second-factor enrolment for the signed-in administrator.
// GET reports the state; POST runs one of "setup", "enable" and "disable".
// The route wrapper (MaybeBasicAuth + WithSecurity) supplies authentication
// and the CSRF check, so a hostile page cannot enrol or drop the factor.
func HandleTOTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		_, enabled, err := loadTOTPState()
		if err != nil {
			log.Printf("TOTP: state unavailable: %v", err)
			http.Error(w, "Two-factor storage unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Enabled bool `json:"enabled"`
		}{Enabled: enabled})

	case http.MethodPost:
		var req struct {
			Action string `json:"action"`
			Code   string `json:"code"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBody)).Decode(&req); err != nil {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		switch req.Action {
		case "setup":
			totpSetup(w, r)
		case "enable":
			totpConfirm(w, r, req.Code, true)
		case "disable":
			totpConfirm(w, r, req.Code, false)
		default:
			http.Error(w, "Invalid action", http.StatusBadRequest)
		}

	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// totpSetup returns the pending secret (generating one on the first call) and
// the URI to scan. It refuses to run once the factor is active: rotating a
// live secret needs disable first, so a lost panel session cannot silently
// swap the authenticator.
func totpSetup(w http.ResponseWriter, r *http.Request) {
	secret, enabled, err := loadTOTPState()
	if err != nil {
		log.Printf("TOTP: setup: state unavailable: %v", err)
		http.Error(w, "Two-factor storage unavailable", http.StatusServiceUnavailable)
		return
	}
	if enabled {
		http.Error(w, "Two-factor authentication is already enabled", http.StatusConflict)
		return
	}
	if secret == "" {
		secret, err = GenerateTOTPSecret()
		if err != nil {
			log.Printf("TOTP: setup: generate secret: %v", err)
			http.Error(w, "Could not enrol", http.StatusInternalServerError)
			return
		}
		if err := storePendingTOTPSecret(secret); err != nil {
			log.Printf("TOTP: setup: store secret: %v", err)
			http.Error(w, "Could not enrol", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Secret  string `json:"secret"`
		Otpauth string `json:"otpauth"`
	}{Secret: secret, Otpauth: totpURI(secret)})
}

// totpConfirm verifies a code against the stored secret and then activates
// (enable=true) or removes (enable=false) the second factor. A wrong code
// costs one unit of the shared brute-force budget and is logged like a wrong
// password.
func totpConfirm(w http.ResponseWriter, r *http.Request, code string, enable bool) {
	secret, enabled, err := loadTOTPState()
	if err != nil {
		log.Printf("TOTP: confirm: state unavailable: %v", err)
		http.Error(w, "Two-factor storage unavailable", http.StatusServiceUnavailable)
		return
	}
	if enable && enabled {
		http.Error(w, "Two-factor authentication is already enabled", http.StatusConflict)
		return
	}
	if !enable && !enabled {
		http.Error(w, "Two-factor authentication is not enabled", http.StatusBadRequest)
		return
	}
	if enable && secret == "" {
		http.Error(w, "Run setup first", http.StatusBadRequest)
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
	if enable {
		if err := enableTOTP(); err != nil {
			log.Printf("TOTP: enable: %v", err)
			http.Error(w, "Could not enable two-factor authentication", http.StatusInternalServerError)
			return
		}
		observability.Event(slog.LevelInfo, "totp_enabled", "two-factor authentication enabled", "client", ClientIP(r))
	} else {
		if err := disableTOTP(); err != nil {
			log.Printf("TOTP: disable: %v", err)
			http.Error(w, "Could not disable two-factor authentication", http.StatusInternalServerError)
			return
		}
		observability.Event(slog.LevelInfo, "totp_disabled", "two-factor authentication disabled", "client", ClientIP(r))
	}
	w.WriteHeader(http.StatusNoContent)
}
