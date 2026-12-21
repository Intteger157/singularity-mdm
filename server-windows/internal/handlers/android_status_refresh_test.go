package handlers

import (
	"context"
	"testing"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestAndroidStatusRefreshUsesStoredInventory(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_android_status_refresh")
	t.Setenv("GO_MDM_STANDALONE", "true")
	exec := func(statement string) {
		t.Helper()
		if err := database.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	assert := func(query string) {
		t.Helper()
		var ok bool
		if err := database.Raw(query).Row().Scan(&ok); err != nil || !ok {
			t.Fatalf("assert %s: %v, %v", query, ok, err)
		}
	}
	exec(`
		CREATE TABLE devices (id int PRIMARY KEY, configurationid int NOT NULL, info text, lastupdate bigint);
		CREATE TABLE applications (id int PRIMARY KEY, pkg text, type text);
		CREATE TABLE applicationversions (id int PRIMARY KEY, applicationid int, version text, url text);
		CREATE TABLE configurationapplications (configurationid int, applicationid int, applicationversionid int, action int);
		CREATE TABLE configurationapplicationparameters (configurationid int, applicationid int, skipversioncheck bool);
		CREATE TABLE uploadedfiles (id int PRIMARY KEY, devicepath text, uploadtime bigint);
		CREATE TABLE configurationfiles (id int PRIMARY KEY, configurationid int, devicepath text, fileid int, remove bool);
		CREATE TABLE devicestatuses (deviceid int PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
			configfilesstatus text, applicationsstatus text);
		INSERT INTO devices VALUES
			(1, 7, '{"applications":[{"pkg":"required","version":"1"}],"files":[{"path":"old","lastUpdate":10}],"mdmMode":"legacy"}', 123),
			(2, 7, NULL, 0), (3, 7, '{bad', 456), (4, 8, '{}', 100);
		INSERT INTO devicestatuses VALUES (1,'UP_TO_DATE','SUCCESS'), (3,'UP_TO_DATE','SUCCESS'), (4,'OTHER','SUCCESS');
		INSERT INTO applications VALUES (1, 'required', 'app');
		INSERT INTO applicationversions VALUES (2, 1, '2', 'new.apk');
		INSERT INTO configurationapplications VALUES (7, 1, 2, 1);
		INSERT INTO uploadedfiles VALUES (1, 'new', 20);
		INSERT INTO configurationfiles VALUES (1, 7, NULL, 1, false);
	`)
	for i := 0; i < 2; i++ {
		if err := prepareAndroidStatusRefresh(database); err != nil {
			t.Fatal(err)
		}
		if err := queueAndroidStatusForConfigurations(database, []int{7}); err != nil {
			t.Fatal(err)
		}
	}
	assert("SELECT count(*)=3 FROM hmdm_android_status_refresh")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	lock := database.Begin()
	defer lock.Rollback()
	if err := lock.Exec("SELECT id FROM devices WHERE id=1 FOR NO KEY UPDATE").Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if worked, err := refreshQueuedAndroidStatus(ctx, database); err != nil || !worked {
			t.Fatalf("process next unlocked device: %v, %v", worked, err)
		}
	}
	assert("SELECT count(*)=1 AND min(deviceid)=1 FROM hmdm_android_status_refresh")
	if err := lock.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	if worked, err := refreshQueuedAndroidStatus(ctx, database); err != nil || !worked {
		t.Fatalf("process offline device: %v, %v", worked, err)
	}
	assert("SELECT configfilesstatus='MISSING' AND applicationsstatus='VERSION_MISMATCH' FROM devicestatuses WHERE deviceid=1")
	assert("SELECT configfilesstatus='OTHER' AND applicationsstatus='FAILURE' FROM devicestatuses WHERE deviceid=2")
	assert("SELECT configfilesstatus='UP_TO_DATE' AND applicationsstatus='SUCCESS' FROM devicestatuses WHERE deviceid=3")
	assert("SELECT configfilesstatus='OTHER' AND applicationsstatus='SUCCESS' FROM devicestatuses WHERE deviceid=4")
	assert("SELECT lastupdate=123 FROM devices WHERE id=1")
	assert("SELECT count(*)=0 FROM hmdm_android_status_refresh")

	if err := queueAndroidStatusForDevices(database, []int{1}); err != nil {
		t.Fatal(err)
	}
	exec("ALTER TABLE applicationversions RENAME TO unavailable_versions")
	if worked, err := refreshQueuedAndroidStatus(ctx, database); err != nil || !worked {
		t.Fatalf("retry missing dependency: %v, %v", worked, err)
	}
	assert("SELECT next_attempt>now() FROM hmdm_android_status_refresh WHERE deviceid=1")
	if worked, err := refreshQueuedAndroidStatus(ctx, database); err != nil || worked {
		t.Fatalf("too early to retry: %v, %v", worked, err)
	}
	exec(`ALTER TABLE unavailable_versions RENAME TO applicationversions;
		UPDATE applicationversions SET version='1' WHERE id=2;
		UPDATE uploadedfiles SET devicepath='old', uploadtime=10 WHERE id=1;`)
	if err := queueAndroidStatusForDevices(database, []int{1}); err != nil {
		t.Fatal(err)
	}
	if worked, err := refreshQueuedAndroidStatus(ctx, database); err != nil || !worked {
		t.Fatalf("process repeated configuration change: %v, %v", worked, err)
	}
	assert("SELECT configfilesstatus='UP_TO_DATE' AND applicationsstatus='SUCCESS' FROM devicestatuses WHERE deviceid=1")
}
