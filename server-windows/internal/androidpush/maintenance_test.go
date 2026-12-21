package androidpush

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
	"gorm.io/gorm"
)

func testDatabase(t *testing.T, schema string) *gorm.DB {
	t.Helper()
	database := testsupport.OpenSchema(t, schema)
	dsn := os.Getenv(testsupport.DatabaseURLEnv) + " search_path=" + schema
	ctx := context.Background()
	if err := db.BootstrapLegacySchema(ctx, dsn, "test-android-worker-password"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		scheduled, err := prepareMaintenance(ctx, database)
		if err != nil || !scheduled {
			t.Fatalf("prepare maintenance: schedules = %v, error = %v", scheduled, err)
		}
	}
	execTestSQL(t, database, `
		INSERT INTO customers (id, name, filesdir, prefix) VALUES (2, 'other', 'other', 'e2-');
		INSERT INTO devices (id, number, oldnumber, configurationid, customerid) VALUES
			(10, 'android-current', 'android-original', 1, 1),
			(11, 'android-other', NULL, 1, 2),
			(12, 'android-second', NULL, 1, 1);
		INSERT INTO devicegroups (deviceid, groupid) VALUES (10, 1), (11, 1);
	`)
	return database
}

func execTestSQL(t *testing.T, database *gorm.DB, query string, args ...any) {
	t.Helper()
	if err := database.Exec(query, args...).Error; err != nil {
		t.Fatal(err)
	}
}

func assertCount(t *testing.T, database *gorm.DB, want int, query string, args ...any) {
	t.Helper()
	var got int
	if err := database.Raw(query, args...).Row().Scan(&got); err != nil || got != want {
		t.Fatalf("%s = %d, want %d (error %v)", query, got, want, err)
	}
}

func TestScheduledAndroidPushesAreAtomicAndScoped(t *testing.T) {
	database := testDatabase(t, "it_android_push_schedule")
	ctx := context.Background()
	zone := time.FixedZone("Test +3", 3*60*60)
	minute := time.Date(2026, time.December, 6, 9, 37, 0, 0, zone)
	execTestSQL(t, database, `
		INSERT INTO plugin_push_schedule
			(customerid, scope, groupid, deviceid, messagetype, payload, minbit, hourbit, daybit, weekdaybit, monthbit)
		SELECT 1, scope, groupid, deviceid, messagetype, '{"value":1}',
			set_bit(B'0'::bit(60), i, 1), set_bit(B'0'::bit(24), 9, 1), set_bit(B'0'::bit(31), 5, 1),
			set_bit(B'0'::bit(7), 0, 1), set_bit(B'0'::bit(12), 11, 1)
		FROM (VALUES ('group', 1, 0, 'scheduled-group', 37), ('device', 0, 11, 'wrong-tenant', 37),
		             ('all', 0, 0, 'wrong-minute', 38)) AS fixture(scope, groupid, deviceid, messagetype, i)
	`)

	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- enqueueScheduled(ctx, database, minute, true) }()
	}
	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	assertCount(t, database, 1, "SELECT count(*) FROM plugin_push_messages")
	assertCount(t, database, 1, "SELECT count(*) FROM plugin_push_messages WHERE deviceid=10 AND messagetype='scheduled-group' AND ts=?", minute.UnixMilli())
	assertCount(t, database, 1, "SELECT count(*) FROM pendingpushes")
	assertCount(t, database, 1, "SELECT count(*) FROM hmdm_android_mqtt_queue")
	assertCount(t, database, 2, "SELECT count(*) FROM hmdm_android_push_runs")

	if err := enqueueScheduled(ctx, database, minute.Add(time.Minute), false); err != nil {
		t.Fatal(err)
	}
	assertCount(t, database, 2, "SELECT count(*) FROM plugin_push_messages WHERE ts=?", minute.Add(time.Minute).UnixMilli())
	assertCount(t, database, 3, "SELECT count(*) FROM pendingpushes")
	assertCount(t, database, 1, "SELECT count(*) FROM hmdm_android_mqtt_queue")
}

func TestAndroidMQTTRetryPreservesPolling(t *testing.T) {
	database := testDatabase(t, "it_android_push_retry")
	if err := Enqueue(database, "configUpdated", nil, []int{10}, true); err != nil {
		t.Fatal(err)
	}
	if err := Enqueue(database, "inventoryScan", nil, []int{12}, false); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now().Add(time.Second)
	work := func(now time.Time, result error, wantWork bool) {
		t.Helper()
		gotWork, err := processMQTT(ctx, database, now, func(number, messageType string, payload *string) error {
			if number != "android-original" || messageType != "configUpdated" || payload != nil {
				t.Fatalf("unexpected MQTT envelope: %q, %q, %v", number, messageType, payload)
			}
			return result
		})
		if err != nil || gotWork != wantWork {
			t.Fatalf("process MQTT = %v, %v, want work = %v", gotWork, err, wantWork)
		}
	}
	work(now, errors.New("broker unavailable"), true)
	assertCount(t, database, 1, "SELECT count(*) FROM hmdm_android_mqtt_queue WHERE attempts=1")
	work(now, nil, false)
	work(now.Add(2*time.Second), nil, true)
	assertCount(t, database, 0, "SELECT count(*) FROM hmdm_android_mqtt_queue")
	assertCount(t, database, 2, "SELECT count(*) FROM pendingpushes WHERE status=0")
}

func TestAndroidRetentionUsesCustomerSettings(t *testing.T) {
	database := testDatabase(t, "it_android_push_retention")
	ctx := context.Background()
	now := time.Now()
	old := now.Add(-14 * 24 * time.Hour).UnixMilli()
	execTestSQL(t, database, `
		INSERT INTO plugin_deviceinfo_settings (customerid, datapreserveperiod) VALUES (1, 1), (2, 30)
	`)
	execTestSQL(t, database, `
		INSERT INTO plugin_deviceinfo_deviceparams (customerid, deviceid, ts) VALUES (1, 10, ?), (2, 11, ?)
	`, old, old)
	execTestSQL(t, database, `
		INSERT INTO plugin_devicelocation_history (customerid, deviceid, ts, lat, lon)
		VALUES (1, 10, ?, 0, 0), (1, 10, ?, 0, 0)
	`, now.Add(-91*24*time.Hour).UnixMilli(), old)
	if err := Enqueue(database, "configUpdated", nil, []int{10, 11, 12}, true); err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, database, `
		UPDATE pendingpushes p SET createtime=?, status=CASE WHEN m.deviceid=11 THEN 1 ELSE 0 END,
			sendtime=CASE WHEN m.deviceid=11 THEN CAST(? AS bigint) END
		FROM pushmessages m WHERE m.id=p.messageid AND m.deviceid IN (10, 11)
	`, old, old)
	if err := purgeNotifications(ctx, database, now); err != nil {
		t.Fatal(err)
	}
	if err := purgeHistory(ctx, database, now, true); err != nil {
		t.Fatal(err)
	}
	assertCount(t, database, 1, "SELECT count(*) FROM pendingpushes")
	assertCount(t, database, 1, "SELECT count(*) FROM hmdm_android_mqtt_queue")
	assertCount(t, database, 0, "SELECT count(*) FROM plugin_deviceinfo_deviceparams WHERE customerid=1")
	assertCount(t, database, 1, "SELECT count(*) FROM plugin_deviceinfo_deviceparams WHERE customerid=2")
	assertCount(t, database, 1, "SELECT count(*) FROM plugin_devicelocation_history WHERE ts=?", old)
}
