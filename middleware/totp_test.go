// SPDX-License-Identifier: MIT

package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// rfc6238Secret is the ASCII test secret of RFC 6238 Appendix B encoded as
// base32 — the value every TOTP implementation checks itself against.
const rfc6238Secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestTOTPMatchesRFC6238Vectors(t *testing.T) {
	// The RFC publishes eight-digit codes; Lanpaper serves six, so the
	// expectation is the RFC value's last six digits.
	vectors := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
		{20000000000, "353130"},
	}
	for _, v := range vectors {
		got, err := totpCodeAt(rfc6238Secret, v.unix/int64(totpStep/time.Second))
		if err != nil {
			t.Fatalf("unix=%d: %v", v.unix, err)
		}
		if got != v.want {
			t.Errorf("unix=%d: got %s, want %s", v.unix, got, v.want)
		}
	}
}

func TestVerifyTOTPCodeWindowAndShape(t *testing.T) {
	now := time.Unix(1234567890, 0)
	code, err := totpCodeAt(rfc6238Secret, totpCounter(now))
	if err != nil {
		t.Fatal(err)
	}
	if code != "005924" {
		t.Fatalf("code for the vector instant = %s, want 005924", code)
	}
	if !VerifyTOTPCode(rfc6238Secret, code, now) {
		t.Fatal("current code rejected")
	}
	if !VerifyTOTPCode(rfc6238Secret, code, now.Add(30*time.Second)) {
		t.Fatal("code from the previous step rejected: clock drift would lock the admin out")
	}
	if !VerifyTOTPCode(rfc6238Secret, " "+code+" ", now) {
		t.Fatal("code pasted with surrounding spaces rejected")
	}
	if VerifyTOTPCode(rfc6238Secret, code, now.Add(120*time.Second)) {
		t.Fatal("stale code accepted")
	}
	if VerifyTOTPCode(rfc6238Secret, "000000", now) {
		t.Fatal("wrong code accepted")
	}
	if VerifyTOTPCode(rfc6238Secret, "12345", now) || VerifyTOTPCode(rfc6238Secret, "abcdef", now) {
		t.Fatal("malformed code accepted")
	}
	if VerifyTOTPCode("", code, now) {
		t.Fatal("code accepted against an empty secret")
	}
}

func TestGenerateTOTPSecretShape(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if len(secret) != 32 { // 160 bits of base32 without padding
		t.Fatalf("secret length = %d, want 32", len(secret))
	}
	again, err := totpCodeAt(secret, 1)
	if err != nil {
		t.Fatalf("generated secret does not decode: %v", err)
	}
	other, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	same, err := totpCodeAt(other, 1)
	if err != nil {
		t.Fatal(err)
	}
	if again == same {
		t.Fatal("two generated secrets produce the same code")
	}
}

func totpRequest(t *testing.T, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/totp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "10.0.0.9:1234"
	rec := httptest.NewRecorder()
	HandleTOTP(rec, req)
	return rec
}

func loginWithTOTP(t *testing.T, code string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"username":"admin","password":"correct horse"`
	if code != "" {
		body += `,"totp":"` + code + `"`
	}
	body += `}`
	req := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "10.0.0.9:1234"
	rec := httptest.NewRecorder()
	HandleSession(rec, req)
	return rec
}

// TestHandleTOTPEnrolmentAndLoginGate walks the full lifecycle: enrol, gate
// the sign-in form, then drop the factor again — all through the handlers the
// routes call, with the brute-force budget reset first.
func TestHandleTOTPEnrolmentAndLoginGate(t *testing.T) {
	resetLimiter(t)
	withAdminCredentials(t)
	useSessionDir(t)

	// Fresh installation: nothing enrolled, sign-in works with the password.
	rec := totpRequest(t, http.MethodGet, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("initial state: status %d body %q", rec.Code, rec.Body.String())
	}
	if got := loginWithTOTP(t, ""); got.Code != http.StatusNoContent {
		t.Fatalf("password-only login before enrolment: status %d body %q", got.Code, got.Body.String())
	}

	// Setup returns a secret and a provisioning URI.
	rec = totpRequest(t, http.MethodPost, `{"action":"setup"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("setup: status %d body %q", rec.Code, rec.Body.String())
	}
	var setup struct {
		Secret  string `json:"secret"`
		Otpauth string `json:"otpauth"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&setup); err != nil {
		t.Fatal(err)
	}
	if setup.Secret == "" || !strings.HasPrefix(setup.Otpauth, "otpauth://totp/") {
		t.Fatalf("setup answer lacks secret or uri: %+v", setup)
	}

	// A wrong code must not enable the factor, and must answer with the
	// machine-readable code the sign-in form understands.
	rec = totpRequest(t, http.MethodPost, `{"action":"enable","code":"000000"}`)
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("X-Error-Code") != "totp_invalid" {
		t.Fatalf("enable with wrong code: status %d code %q", rec.Code, rec.Header().Get("X-Error-Code"))
	}

	code, err := totpCodeAt(setup.Secret, totpCounter(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if rec := totpRequest(t, http.MethodPost, `{"action":"enable","code":"`+code+`"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("enable: status %d body %q", rec.Code, rec.Body.String())
	}
	rec = totpRequest(t, http.MethodGet, "")
	if !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("state after enable: %q", rec.Body.String())
	}
	// Enrolling twice is refused: rotating a live secret needs disable first.
	if rec := totpRequest(t, http.MethodPost, `{"action":"setup"}`); rec.Code != http.StatusConflict {
		t.Fatalf("second setup: status %d, want 409", rec.Code)
	}

	// The sign-in form now demands the second factor.
	rec = loginWithTOTP(t, "")
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("X-Error-Code") != "totp_required" {
		t.Fatalf("login without code: status %d code %q", rec.Code, rec.Header().Get("X-Error-Code"))
	}
	rec = loginWithTOTP(t, "000000")
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("X-Error-Code") != "totp_invalid" {
		t.Fatalf("login with wrong code: status %d code %q", rec.Code, rec.Header().Get("X-Error-Code"))
	}
	code, err = totpCodeAt(setup.Secret, totpCounter(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if rec := loginWithTOTP(t, code); rec.Code != http.StatusNoContent {
		t.Fatalf("login with code: status %d body %q", rec.Code, rec.Body.String())
	}

	// Disabling needs a valid code too, then the password alone works again.
	if rec := totpRequest(t, http.MethodPost, `{"action":"disable","code":"000000"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("disable with wrong code: status %d, want 401", rec.Code)
	}
	code, err = totpCodeAt(setup.Secret, totpCounter(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if rec := totpRequest(t, http.MethodPost, `{"action":"disable","code":"`+code+`"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("disable: status %d body %q", rec.Code, rec.Body.String())
	}
	if rec := totpRequest(t, http.MethodGet, ""); !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("state after disable: %q", rec.Body.String())
	}
	if rec := loginWithTOTP(t, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("password-only login after disable: status %d body %q", rec.Code, rec.Body.String())
	}
}
