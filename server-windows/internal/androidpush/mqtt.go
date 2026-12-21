package androidpush

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
)

var errInvalidMessage = errors.New("invalid MQTT topic or payload")

// MQTT publishes the envelope understood by installed Android launchers.
type MQTT struct {
	client mqtt.Client
}

func ConnectMQTT(address, username, password string) *MQTT {
	if address == "" {
		return nil
	}
	options := mqtt.NewClientOptions().AddBroker(address).SetClientID("HMDMGo-" + uuid.NewString()).
		SetUsername(username).SetPassword(password).SetProtocolVersion(4).
		SetConnectTimeout(5 * time.Second).SetConnectRetry(true).SetWriteTimeout(5 * time.Second)
	client := mqtt.NewClient(options)
	client.Connect()
	return &MQTT{client: client}
}

func (broker *MQTT) Connected() bool {
	return broker != nil && broker.client.IsConnectionOpen()
}

// Publish waits for the MQTT acknowledgement up to the configured write timeout.
func (broker *MQTT) Publish(number, messageType string, payload *string) error {
	if number == "" || !utf8.ValidString(number) || len(number) > 65535 ||
		strings.ContainsAny(number, "\x00+#") || strings.HasPrefix(number, "$") {
		return errInvalidMessage
	}
	var data json.RawMessage
	if payload != nil {
		data = json.RawMessage(*payload)
	}
	body, err := json.Marshal(struct {
		MessageType string          `json:"messageType"`
		Payload     json.RawMessage `json:"payload"`
	}{messageType, data})
	if err != nil {
		return errInvalidMessage
	}
	token := broker.client.Publish(number, 2, false, body)
	if !token.WaitTimeout(5 * time.Second) {
		return errors.New("MQTT publish timed out")
	}
	return token.Error()
}

func InvalidMessage(err error) bool {
	return errors.Is(err, errInvalidMessage)
}
