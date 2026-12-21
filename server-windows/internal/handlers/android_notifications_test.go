package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestAndroidNotificationsWithJavaQueue(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_android_notifications")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })

	if err := database.Exec(`
		CREATE TABLE devices (id int PRIMARY KEY, number text NOT NULL UNIQUE, oldnumber text,
			customerid int, configurationid int, info text, imeiupdatets bigint);
		CREATE TABLE pushmessages (id serial PRIMARY KEY, messagetype varchar(50) NOT NULL,
			deviceid int NOT NULL REFERENCES devices(id) ON DELETE CASCADE, payload text);
		CREATE TABLE pendingpushes (id serial PRIMARY KEY,
			messageid int NOT NULL UNIQUE REFERENCES pushmessages(id) ON DELETE CASCADE,
			status int NOT NULL DEFAULT 0, createtime bigint NOT NULL, sendtime bigint);
		INSERT INTO devices (id, number, oldnumber) VALUES
			(1, 'phone a+b', 'old phone'), (2, 'other', 'phone a+b'),
			(3, 'parallel', NULL);
		INSERT INTO pushmessages (messagetype, deviceid, payload) VALUES
			('runApp', 1, '{"package":"com.example.app"}'), ('configUpdated', 1, NULL),
			('delivered', 1, NULL), ('unrelated', 2, NULL), ('parallel', 3, NULL);
		INSERT INTO pendingpushes (messageid, status, createtime, sendtime) VALUES
			(1, 0, 101, NULL), (2, 0, 100, NULL), (3, 1, 50, 60),
			(4, 0, 100, NULL), (5, 0, 100, NULL);
		`).Error; err != nil {
		t.Fatal(err)
	}

	const base = "/rest/notifications/device/"
	router := gin.New()
	router.GET(base+":deviceNumber", AndroidNotifications)
	poll := func(number string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, base+url.PathEscape(number), nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	type pushResponse struct {
		Status  string
		Message *string
		Data    []androidPushMessage
	}
	check := func(response *httptest.ResponseRecorder, want pushResponse) {
		t.Helper()
		var got pushResponse
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &got) != nil ||
			!reflect.DeepEqual(got, want) {
			t.Fatalf("poll returned %d %s, want %+v", response.Code, response.Body.String(), want)
		}
	}

	payload := `{"package":"com.example.app"}`
	response := poll("phone a+b")
	check(response, pushResponse{Status: "OK", Data: []androidPushMessage{
		{MessageType: "configUpdated"}, {MessageType: "runApp", Payload: &payload},
	}})
	if response.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("missing Java CORS header")
	}
	check(poll("phone a+b"), pushResponse{Status: "OK", Data: []androidPushMessage{}})
	check(poll("other"), pushResponse{Status: "OK", Data: []androidPushMessage{{MessageType: "unrelated"}}})
	notFound := "error.notfound.device"
	check(poll("unknown"), pushResponse{Status: "ERROR", Message: &notFound})

	if err := database.Exec(`
		WITH queued AS (
			INSERT INTO pushmessages (messagetype, deviceid) VALUES ('inventoryScan', 1) RETURNING id
		) INSERT INTO pendingpushes (messageid, createtime) SELECT id, 102 FROM queued`).Error; err != nil {
		t.Fatal(err)
	}
	check(poll("old phone"), pushResponse{Status: "OK", Data: []androidPushMessage{{MessageType: "inventoryScan"}}})

	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { responses <- poll("parallel") }()
	}
	total := 0
	for range 2 {
		response := <-responses
		var result pushResponse
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil ||
			result.Status != "OK" || result.Data == nil {
			t.Errorf("concurrent poll returned %d %s", response.Code, response.Body.String())
		}
		total += len(result.Data)
	}
	if total != 1 {
		t.Fatalf("concurrent polls delivered %d messages, want 1", total)
	}
	var queueMarked bool
	if err := database.Raw(`
		SELECT count(*) = 6 AND
			bool_and(status = 1 AND
				CASE WHEN messageid = 3 THEN sendtime = 60 ELSE sendtime > createtime END AND sendtime IS NOT NULL)
		FROM pendingpushes`).Scan(&queueMarked).Error; err != nil || !queueMarked {
		t.Fatalf("expected existing queue rows with Java delivery status and timestamps, got %v (error: %v)", queueMarked, err)
	}
}
