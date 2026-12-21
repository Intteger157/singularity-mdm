package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestLegacyCurrentUserWithJavaSchema(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_legacy_current_user")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })

	if err := database.Exec(`
		CREATE TABLE customers (id integer PRIMARY KEY, master boolean, lastlogintime bigint);
		CREATE TABLE userroles (id integer PRIMARY KEY, name text, superadmin boolean);
		CREATE TABLE users (
			id integer PRIMARY KEY, login text, name text, email text, customerid integer, userroleid integer,
			alldevicesavailable boolean, allconfigavailable boolean, passwordreset boolean, twofactoraccepted boolean,
			lastloginfail bigint, authtoken text, password text, passwordresettoken text, twofactorsecret text
		);
		CREATE TABLE permissions (id integer PRIMARY KEY, name text, superadmin boolean);
		CREATE TABLE userrolepermissions (roleid integer, permissionid integer);
		CREATE TABLE groups (id integer PRIMARY KEY, name text);
		CREATE TABLE configurations (id integer PRIMARY KEY, name text);
		CREATE TABLE userdevicegroupsaccess (userid integer, groupid integer);
		CREATE TABLE userconfigurationaccess (userid integer, configurationid integer);
		INSERT INTO customers (id, master) VALUES (1, true), (2, false);
		INSERT INTO userroles VALUES (1, 'operator', false), (2, 'admin', true), (3, 'empty', false);
		INSERT INTO users VALUES
			(1, 'operator', 'Operator', 'op@example.test', 1, 1, false, false, false, true, 42,
			 'operator-session', 'hash', 'reset', 'two-factor'),
			(2, 'other', 'Other', 'operator', 2, 2, true, true, false, false, 0,
			 'other-session', 'other-hash', NULL, NULL),
			(3, 'reset', 'Reset', NULL, 1, 1, true, true, true, false, 0, 'reset-session', 'hash', NULL, NULL),
			(4, 'empty', NULL, NULL, 1, 3, true, true, false, false, 0, 'empty-session', 'hash', NULL, NULL);
		INSERT INTO permissions VALUES (1, 'devices', false), (2, 'settings', false);
		INSERT INTO userrolepermissions VALUES (1, 1), (1, 1), (2, 2);
		INSERT INTO groups VALUES (1, 'assigned group'), (2, 'other group');
		INSERT INTO configurations VALUES (1, 'assigned config'), (2, 'other config');
		INSERT INTO userdevicegroupsaccess VALUES (1, 1), (2, 2);
		INSERT INTO userconfigurationaccess VALUES (1, 1), (2, 2);
	`).Error; err != nil {
		t.Fatalf("create legacy profile fixture: %v", err)
	}

	const secret = "test-console-secret"
	const path = "/rest/private/users/current"
	router := gin.New()
	router.GET(path, LegacyCurrentUser(secret))
	request := func(t *testing.T, login, token string, status int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if login != "" {
			raw, err := auth.MintConsoleJWT(secret, login, token, false)
			if err != nil {
				t.Fatalf("mint JWT: %v", err)
			}
			req.Header.Set("Authorization", "Bearer "+raw)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("profile status = %d, want %d, body %s", rec.Code, status, rec.Body.String())
		}
		return rec.Body.String()
	}

	var response struct {
		Status  string  `json:"status"`
		Message *string `json:"message"`
		Data    struct {
			ID             uint `json:"id"`
			CustomerID     int  `json:"customerId"`
			MasterCustomer bool `json:"masterCustomer"`
			UserRole       struct {
				ID          uint `json:"id"`
				SuperAdmin  bool `json:"superAdmin"`
				Permissions []struct {
					Name string `json:"name"`
				} `json:"permissions"`
			} `json:"userRole"`
			Groups         []map[string]any `json:"groups"`
			Configurations []map[string]any `json:"configurations"`
		} `json:"data"`
	}
	for _, login := range []string{"OPERATOR", "op@example.test"} {
		body := request(t, login, "operator-session", http.StatusOK)
		if err := json.Unmarshal([]byte(body), &response); err != nil {
			t.Fatalf("parse legacy profile: %v", err)
		}
		data := response.Data
		if response.Status != "OK" || response.Message != nil || data.ID != 1 || data.CustomerID != 1 || !data.MasterCustomer ||
			data.UserRole.ID != 1 || data.UserRole.SuperAdmin || len(data.UserRole.Permissions) != 1 || data.UserRole.Permissions[0].Name != "devices" ||
			len(data.Groups) != 1 || data.Groups[0]["name"] != "assigned group" ||
			len(data.Configurations) != 1 || data.Configurations[0]["name"] != "assigned config" {
			t.Fatalf("unexpected legacy profile %s", body)
		}
		for _, field := range []string{`"authToken"`, `"password"`, `"passwordResetToken"`, `"twoFactorSecret"`} {
			if strings.Contains(body, field) {
				t.Errorf("legacy profile exposes %s", field)
			}
		}
	}

	body := request(t, "empty", "empty-session", http.StatusOK)
	if !strings.Contains(body, `"permissions":[]`) || !strings.Contains(body, `"groups":[]`) || !strings.Contains(body, `"configurations":[]`) {
		t.Fatalf("empty profile must have empty lists, got %s", body)
	}
	request(t, "", "", http.StatusForbidden)
	request(t, "operator", "", http.StatusForbidden)
	request(t, "operator", "other-session", http.StatusForbidden)
	request(t, "unknown", "operator-session", http.StatusForbidden)
	request(t, "reset", "reset-session", http.StatusForbidden)

	t.Run("password change", func(t *testing.T) {
		if err := database.Exec("UPDATE users SET password = ? WHERE id = 1", strings.ToLower(auth.HashPasswordFromMD5("OLD-MD5"))).Error; err != nil {
			t.Fatal(err)
		}
		router.PUT(path, LegacyChangePassword(secret))
		router.POST("/rest/public/jwt/login", ConsolePasswordLogin(secret))
		jwt, err := auth.MintConsoleJWT(secret, "OPERATOR", "operator-session", false)
		if err != nil {
			t.Fatal(err)
		}
		change := func(body string, status int) string {
			t.Helper()
			req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+jwt)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != status {
				t.Fatalf("change status = %d, want %d, body %s", rec.Code, status, rec.Body.String())
			}
			return rec.Body.String()
		}
		for _, tt := range []struct{ body, message string }{
			{`{"id":2,"login":"other","oldPassword":"OLD-MD5","newPassword":"NEW-MD5"}`, "error.permission.denied"},
			{`{"id":1,"login":"other","oldPassword":"OLD-MD5","newPassword":"NEW-MD5"}`, "error.permission.denied"},
			{`{"id":1,"login":"operator","oldPassword":"wrong","newPassword":"NEW-MD5"}`, "error.password.wrong"},
			{`{"id":1,"login":"operator","oldPassword":"OLD-MD5"}`, "error.password.wrong"},
			{`{"id":1,"login":"operator","oldPassword":"OLD-MD5","newPassword":""}`, "error.password.empty"},
		} {
			if got := change(tt.body, http.StatusOK); !strings.Contains(got, `"status":"ERROR"`) || !strings.Contains(got, tt.message) {
				t.Fatalf("change error = %s, want %s", got, tt.message)
			}
		}
		body := `{"id":1,"login":"op@example.test","oldPassword":"OLD-MD5","newPassword":"NEW-MD5"}`
		got := change(body, http.StatusOK)
		if !strings.Contains(got, `"status":"OK"`) || !strings.Contains(got, "success.operation.completed") {
			t.Fatalf("unexpected success response: %s", got)
		}
		for _, field := range []string{`"authToken"`, `"password"`, `"passwordResetToken"`, `"twoFactorSecret"`} {
			if strings.Contains(got, field) {
				t.Errorf("password change exposes %s", field)
			}
		}
		change(body, http.StatusForbidden)
		request(t, "operator", "operator-session", http.StatusForbidden)

		var account struct {
			PasswordResetToken *string `gorm:"column:passwordresettoken"`
			TwoFactorSecret    string  `gorm:"column:twofactorsecret"`
			TwoFactorAccepted  bool    `gorm:"column:twofactoraccepted"`
			AuthToken          string  `gorm:"column:authtoken"`
		}
		if err := database.Table("users").Where("id = 1").Take(&account).Error; err != nil {
			t.Fatal(err)
		}
		if account.PasswordResetToken != nil || account.TwoFactorSecret != "two-factor" || !account.TwoFactorAccepted || account.AuthToken == "operator-session" {
			t.Fatalf("unexpected account state after password change: %+v", account)
		}
		login := httptest.NewRequest(http.MethodPost, "/rest/public/jwt/login", strings.NewReader(`{"login":"operator","password":"NEW-MD5"}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, login)
		if rec.Code != http.StatusOK {
			t.Fatalf("login using new password: status = %d, body %s", rec.Code, rec.Body.String())
		}
		subject, err := auth.ParseConsoleJWT(secret, strings.TrimPrefix(rec.Header().Get("Authorization"), "Bearer "))
		if err != nil || subject.AuthToken != account.AuthToken {
			t.Fatalf("login using new password produced an unexpected JWT: %v", err)
		}
		request(t, "operator", subject.AuthToken, http.StatusOK)
	})
}
