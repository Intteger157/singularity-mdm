package handlers

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestConsolePasswordLoginRejectsMissingCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/login", ConsolePasswordLogin("test-secret"))

	for _, body := range []string{`{"login":"admin"}`, `{"password":"hash"}`, `{"login":null,"password":"hash"}`, `{"login":`} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body)))
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("login body %s returned %d, want 400", body, recorder.Code)
		}
	}
}

func TestConsolePasswordLoginWithJavaSchema(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_console_password_login")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })

	password := fmt.Sprintf("%X", md5.Sum([]byte(rand.Text())))
	const signingKey = "console-login-integration-key"
	secret := base64.StdEncoding.EncodeToString([]byte(signingKey))
	passwordHash := strings.ToLower(auth.HashPasswordFromMD5(password))
	if err := database.Exec(`
		CREATE TABLE customers (id integer PRIMARY KEY, lastlogintime bigint);
		CREATE TABLE userroles (id integer PRIMARY KEY);
		CREATE TABLE users (
			id integer PRIMARY KEY, login text NOT NULL, email text, password text NOT NULL,
			customerid integer NOT NULL, userroleid integer, authtoken text,
			lastloginfail bigint NOT NULL DEFAULT 0
		);
		INSERT INTO customers (id) VALUES (1);
		INSERT INTO userroles (id) VALUES (1);
	`).Error; err != nil {
		t.Fatalf("create login fixture: %v", err)
	}
	if err := database.Exec(`
		INSERT INTO users (id, login, email, password, customerid, userroleid, authtoken)
		VALUES (1, 'operator', 'op@example.test', ?, 1, 1, NULL),
		       (2, 'other', 'operator', ?, 1, 1, 'other-token')
	`, passwordHash, passwordHash).Error; err != nil {
		t.Fatalf("insert console user: %v", err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/login", ConsolePasswordLogin(secret))
	var initialAuthToken string
	for _, identifier := range []string{"OPERATOR", "OP@example.test"} {
		body := `{"login":"` + identifier + `","password":"` + password + `"}`
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body)))
		if recorder.Code != http.StatusOK {
			t.Fatalf("login for %q returned %d, want 200", identifier, recorder.Code)
		}
		var response struct {
			Token string `json:"id_token"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode login response: %v", err)
		}
		if got := recorder.Header().Get("Authorization"); got != "Bearer "+response.Token {
			t.Fatal("Authorization header does not match id_token")
		}
		token, err := jwt.Parse(response.Token, func(*jwt.Token) (any, error) {
			return []byte(signingKey), nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS512.Alg()}))
		if err != nil {
			t.Fatalf("verify returned JWT: %v", err)
		}

		var user passwordLoginUser
		if err := database.Table("users").Where("id = ?", 1).Take(&user).Error; err != nil {
			t.Fatalf("reload console user: %v", err)
		}
		claims := token.Claims.(jwt.MapClaims)
		if user.AuthToken == nil || len(*user.AuthToken) != 20 || claims["sub"] != "operator" || claims["token"] != *user.AuthToken {
			t.Fatal("JWT subject or session token does not match the Java user")
		}

		if initialAuthToken == "" {
			initialAuthToken = *user.AuthToken
		}
		if *user.AuthToken != initialAuthToken {
			t.Fatal("repeated password login rotated the stored session token")
		}

		staleUser := models.User{ID: user.ID}
		reused, err := ensureConsoleAuthToken(database, &staleUser)
		if err != nil || reused != *user.AuthToken {
			t.Fatalf("another login should reuse the stored session token: %v", err)
		}
	}

	var lastLogin int64
	if err := database.Table("customers").Where("id = ?", 1).Pluck("lastlogintime", &lastLogin).Error; err != nil || lastLogin == 0 {
		t.Fatalf("customer login activity was not recorded: %v", err)
	}

	ctx := context.Background()
	if _, err := loginConsoleWithPassword(ctx, database, secret, "operator", "incorrect"); !errors.Is(err, errConsoleLoginRejected) {
		t.Fatalf("invalid password returned %v, want rejection", err)
	}
	var lastFailure int64
	if err := database.Table("users").Where("id = ?", 1).Pluck("lastloginfail", &lastFailure).Error; err != nil || lastFailure == 0 {
		t.Fatalf("failed login time was not recorded: %v", err)
	}
	if err := database.Table("users").Where("id = ?", 1).Update("lastloginfail", time.Now().UnixMilli()).Error; err != nil {
		t.Fatalf("set recent login failure: %v", err)
	}
	if _, err := loginConsoleWithPassword(ctx, database, secret, "operator", password); !errors.Is(err, errConsoleLoginRejected) {
		t.Fatalf("login during cooldown returned %v, want rejection", err)
	}
}
