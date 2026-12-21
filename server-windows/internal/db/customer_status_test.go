package db

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/legacymarketing"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestCustomerStatusActivityThresholds(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		days             int
		status           string
		inactive, paused int
		abandoned        int
	}{
		{3, "customer.new", 0, 0, 0},
		{4, "customer.inactive", 1, 0, 0},
		{8, "customer.inactive", 1, 0, 0},
		{9, "customer.inactive", 2, 0, 0},
		{15, "customer.inactive", 2, 0, 0},
		{16, "customer.abandon", 0, 0, 1},
		{30, "customer.abandon", 0, 0, 2},
		{43, "customer.abandon", 0, 0, 2},
		{44, "customer.denial", 0, 0, 0},
	}
	for _, tt := range tests {
		since := now.Add(-time.Duration(tt.days) * 24 * time.Hour).UnixMilli()
		start := customerActivity{Status: "customer.new", RegistrationTime: &since}
		got := start.afterActivityCheck(now.UnixMilli())
		if got.Status != tt.status || got.InactiveState != tt.inactive ||
			got.PauseState != tt.paused || got.AbandonState != tt.abandoned {
			t.Errorf("registration age %d days: got %s (%d, %d, %d)", tt.days, got.Status,
				got.InactiveState, got.PauseState, got.AbandonState)
		}
		if got.afterActivityCheck(now.UnixMilli()) != got {
			t.Errorf("registration age %d days changed on repeat", tt.days)
		}
	}
}

func TestCustomerStatusRefreshKeepsOnPremiseAccounts(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_customer_status_refresh")
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := database.Exec(`
		CREATE TABLE customers (id int PRIMARY KEY, customerstatus text, registrationtime bigint, lastlogintime bigint,
			email text, language text,
			inactivestate int NOT NULL DEFAULT 0, pausestate int NOT NULL DEFAULT 0, abandonstate int NOT NULL DEFAULT 0);
	`).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Exec(`
		INSERT INTO customers (id, customerstatus, registrationtime, lastlogintime, email, language) VALUES
			(1, 'customer.active', NULL, ?, 'Operator@Example.TEST', 'ru'),
			(2, 'customer.inactive', NULL, ?, NULL, NULL),
			(3, 'customer.onpremise', NULL, ?, NULL, NULL),
			(4, 'customer.new', NULL, NULL, NULL, NULL)
	`, now.Add(-9*24*time.Hour).UnixMilli(), now.UnixMilli(), now.Add(-60*24*time.Hour).UnixMilli()).Error; err != nil {
		t.Fatal(err)
	}
	var discoveries, tags atomic.Int32
	marketing := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/3.0/lists":
			discoveries.Add(1)
			_, _ = io.WriteString(w, `{"lists":[{"id":"test_list"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == fmt.Sprintf("/3.0/lists/test_list/members/%x/tags", md5.Sum([]byte("operator@example.test"))):
			var body struct{ Tags []map[string]string }
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Tags) != 1 ||
				body.Tags[0]["name"] != "pause_2_ru" || body.Tags[0]["status"] != "active" {
				t.Error("unexpected Mailchimp status update")
			}
			tags.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected Mailchimp request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(marketing.Close)
	previousTransport := http.DefaultTransport
	http.DefaultTransport = marketing.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previousTransport })
	mailchimp, err := legacymarketing.NewClient(marketing.URL, base64.StdEncoding.EncodeToString([]byte("test:key")), "")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := refreshCustomerStatuses(context.Background(), database, now, mailchimp); err != nil {
			t.Fatal(err)
		}
	}
	if discoveries.Load() != 1 || tags.Load() != 1 {
		t.Fatalf("got %d audience lookups and %d tag updates, want one of each", discoveries.Load(), tags.Load())
	}
	var actual []customerActivity
	if err := database.Raw("SELECT id, customerstatus, pausestate FROM customers ORDER BY id").Scan(&actual).Error; err != nil {
		t.Fatal(err)
	}
	if len(actual) != 4 || actual[0].Status != "customer.pause" || actual[0].PauseState != 2 ||
		actual[1].Status != "customer.active" || actual[2].Status != "customer.onpremise" || actual[3].Status != "customer.new" {
		t.Fatal("customer refresh changed the wrong statuses")
	}
}
