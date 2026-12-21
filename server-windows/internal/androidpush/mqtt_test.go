package androidpush

import (
	"context"
	"os"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

func TestAndroidMQTTBrokerDelivery(t *testing.T) {
	address := os.Getenv("HMDM_TEST_MQTT_AUTH_URL")
	if address == "" {
		t.Skip("HMDM_TEST_MQTT_AUTH_URL is not set")
	}
	database := testDatabase(t, "it_android_push_mqtt")
	subscriber := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(address).SetProtocolVersion(4).
		SetClientID("hmdm-test-device").SetUsername("hmdm").SetPassword(os.Getenv("HMDM_TEST_MQTT_DEVICE_PASSWORD")))
	if token := subscriber.Connect(); !token.WaitTimeout(5*time.Second) || token.Error() != nil {
		t.Fatalf("connect launcher subscriber: %v", token.Error())
	}
	defer subscriber.Disconnect(0)
	messages := make(chan string, 2)
	if token := subscriber.Subscribe("android-original", 2, func(_ mqtt.Client, msg mqtt.Message) {
		messages <- string(msg.Payload())
	}); !token.WaitTimeout(5*time.Second) || token.Error() != nil {
		t.Fatalf("subscribe to old number: %v", token.Error())
	}
	broker := ConnectMQTT(address, "admin", os.Getenv("HMDM_TEST_MQTT_ADMIN_PASSWORD"))
	defer broker.client.Disconnect(0)
	deadline := time.Now().Add(5 * time.Second)
	for !broker.Connected() && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if !broker.Connected() {
		t.Fatal("publisher did not connect")
	}
	payload := `{"sample":true}`
	if err := Enqueue(database, "configUpdated", &payload, []int{10}, true); err != nil {
		t.Fatal(err)
	}
	if worked, err := processMQTT(context.Background(), database, time.Now(), broker.Publish); !worked || err != nil {
		t.Fatalf("process MQTT queue: worked=%v, error=%v", worked, err)
	}
	select {
	case message := <-messages:
		if message != `{"messageType":"configUpdated","payload":{"sample":true}}` {
			t.Fatalf("wrong launcher envelope: %q", message)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("launcher did not receive MQTT notification")
	}
	assertCount(t, database, 0, "SELECT count(*) FROM hmdm_android_mqtt_queue")
	assertCount(t, database, 1, "SELECT count(*) FROM pendingpushes WHERE status=0")

	token := subscriber.Publish("android-original", 2, false, "device publish")
	token.WaitTimeout(time.Second)
	select {
	case message := <-messages:
		t.Fatalf("device account unexpectedly published %q", message)
	case <-time.After(200 * time.Millisecond):
	}
}
