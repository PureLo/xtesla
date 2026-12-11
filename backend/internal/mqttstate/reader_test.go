package mqttstate

import (
	"bytes"
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestSnapshotReadsRetainedTopics(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()

		header, _, err := readPacket(conn)
		if err != nil {
			serverErr <- err
			return
		}
		if header != 0x10 {
			serverErr <- errors.New("expected connect packet")
			return
		}
		if err := writePacket(conn, 0x20, []byte{0, 0}); err != nil {
			serverErr <- err
			return
		}

		header, _, err = readPacket(conn)
		if err != nil {
			serverErr <- err
			return
		}
		if header != 0x82 {
			serverErr <- errors.New("expected subscribe packet")
			return
		}
		if err := writePacket(conn, 0x90, []byte{0, 1, 0}); err != nil {
			serverErr <- err
			return
		}
		if err := writePublish(conn, "teslamate/cars/1/sentry_mode", "true"); err != nil {
			serverErr <- err
			return
		}
		if err := writePublish(conn, "teslamate/cars/1/is_climate_on", "false"); err != nil {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	reader := New(host, port, "", "", time.Minute, time.Second)
	snapshot, err := reader.Snapshot(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.SentryMode == nil || !*snapshot.SentryMode {
		t.Fatalf("expected sentry mode true, got %#v", snapshot.SentryMode)
	}
	if snapshot.ClimateOn == nil || *snapshot.ClimateOn {
		t.Fatalf("expected climate off, got %#v", snapshot.ClimateOn)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotUsesCache(t *testing.T) {
	reader := New("127.0.0.1", "1", "", "", time.Minute, time.Millisecond)
	sentry := true
	reader.cache[7] = cacheEntry{
		snapshot: Snapshot{SentryMode: &sentry},
		at:       time.Now(),
	}
	snapshot, err := reader.Snapshot(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.SentryMode == nil || !*snapshot.SentryMode {
		t.Fatalf("expected cached sentry mode true, got %#v", snapshot.SentryMode)
	}
}

func TestParseBool(t *testing.T) {
	for value, expected := range map[string]bool{
		"true":  true,
		"1":     true,
		"on":    true,
		"false": false,
		"0":     false,
		"off":   false,
	} {
		parsed := parseBool([]byte(value))
		if parsed == nil || *parsed != expected {
			t.Fatalf("parseBool(%q) = %#v, want %v", value, parsed, expected)
		}
	}
	if parsed := parseBool([]byte("unknown")); parsed != nil {
		t.Fatalf("expected nil for unknown value, got %#v", parsed)
	}
}

func writePublish(w net.Conn, topic, value string) error {
	payload := bytes.NewBuffer(nil)
	payload.Write(encodeString(topic))
	payload.WriteString(value)
	return writePacket(w, 0x31, payload.Bytes())
}
