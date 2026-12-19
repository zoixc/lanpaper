// SPDX-License-Identifier: MIT

package metrics

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestMetricsHaveBoundedLabelsAndRequiredSignals(t *testing.T) {
	ObserveRequest(204, 20*time.Millisecond)
	RateRejected()
	PersistenceFailure()
	AuthFailure("password")
	AuthFailure("totp")
	AuthFailure("publish")
	AuthFailure("stage-from-outside") // must fold into the fixed set
	AuthLockout()
	UnknownHostRejection()
	done := BeginUpload()
	var out bytes.Buffer
	WritePrometheus(&out, 3, 42)
	done()
	text := out.String()
	for _, want := range []string{
		"status_class=\"2xx\"", "lanpaper_active_uploads 1", "lanpaper_processing_queue 0",
		"lanpaper_rate_limit_rejections_total", "lanpaper_active_sessions 3",
		"lanpaper_persistence_failures_total", "lanpaper_disk_usage_bytes 42",
		`lanpaper_auth_failures_total{stage="password"}`,
		`lanpaper_auth_failures_total{stage="totp"}`,
		`lanpaper_auth_failures_total{stage="publish"}`,
		`lanpaper_auth_failures_total{stage="other"}`,
		"lanpaper_auth_lockouts_total 1",
		"lanpaper_unknown_host_rejections_total 1",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	if strings.Contains(text, "path=") || strings.Contains(text, "client=") {
		t.Fatalf("unbounded label exposed: %s", text)
	}
	// Stage labels come from a closed set: caller input never becomes a label.
	if strings.Contains(text, "stage-from-outside") {
		t.Fatalf("caller input leaked into labels: %s", text)
	}
	if n := strings.Count(text, "lanpaper_auth_failures_total{stage="); n != 4 {
		t.Fatalf("auth failure stages = %d, want the 4 fixed ones", n)
	}
}
