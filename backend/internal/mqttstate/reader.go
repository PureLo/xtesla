package mqttstate

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	packetTypeConnect   = 1
	packetTypeConnack   = 2
	packetTypePublish   = 3
	packetTypeSubscribe = 8
	packetTypeSuback    = 9

	packetHeaderSubscribe = packetTypeSubscribe<<4 | 0x02
)

var errNoRetainedState = errors.New("no retained vehicle state")

type Snapshot struct {
	SentryMode *bool
	ClimateOn  *bool
}

type cacheEntry struct {
	snapshot Snapshot
	at       time.Time
}

type Reader struct {
	addr     string
	username string
	password string
	ttl      time.Duration
	timeout  time.Duration

	mu         sync.Mutex
	cache      map[int]cacheEntry
	refreshing map[int]bool
	now        func() time.Time
}

func New(host, port, username, password string, ttl, timeout time.Duration) *Reader {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil
	}
	port = strings.TrimSpace(port)
	if port == "" {
		port = "1883"
	}
	if ttl <= 0 {
		ttl = 10 * time.Second
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	return &Reader{
		addr:       net.JoinHostPort(host, port),
		username:   username,
		password:   password,
		ttl:        ttl,
		timeout:    timeout,
		cache:      make(map[int]cacheEntry),
		refreshing: make(map[int]bool),
		now:        time.Now,
	}
}

func (r *Reader) Snapshot(ctx context.Context, carID int) (Snapshot, error) {
	if r == nil {
		return Snapshot{}, nil
	}
	now := r.now()
	r.mu.Lock()
	cached, ok := r.cache[carID]
	if ok && now.Sub(cached.at) >= r.ttl {
		r.refreshAsyncLocked(carID)
	}
	r.mu.Unlock()
	if ok {
		return cached.snapshot, nil
	}

	snapshot, err := r.read(ctx, carID)
	if err != nil {
		r.mu.Lock()
		if current, exists := r.cache[carID]; !exists || current.at.Before(now) {
			r.cache[carID] = cacheEntry{snapshot: Snapshot{}, at: now}
		}
		r.mu.Unlock()
		return Snapshot{}, err
	}

	r.mu.Lock()
	r.cache[carID] = cacheEntry{snapshot: snapshot, at: now}
	r.mu.Unlock()
	return snapshot, nil
}

// Refresh synchronously updates the cached MQTT state. It is intended for
// startup warmup and background polling so request paths can avoid broker
// latency.
func (r *Reader) Refresh(ctx context.Context, carID int) error {
	if r == nil {
		return nil
	}
	snapshot, err := r.read(ctx, carID)
	if err != nil {
		r.mu.Lock()
		if _, ok := r.cache[carID]; !ok {
			r.cache[carID] = cacheEntry{snapshot: Snapshot{}, at: r.now()}
		}
		r.mu.Unlock()
		return err
	}
	r.mu.Lock()
	r.cache[carID] = cacheEntry{snapshot: snapshot, at: r.now()}
	r.mu.Unlock()
	return nil
}

func (r *Reader) refreshAsyncLocked(carID int) {
	if r.refreshing[carID] {
		return
	}
	r.refreshing[carID] = true
	go func() {
		defer func() {
			r.mu.Lock()
			delete(r.refreshing, carID)
			r.mu.Unlock()
		}()
		snapshot, err := r.read(context.Background(), carID)
		if err != nil {
			return
		}
		r.mu.Lock()
		r.cache[carID] = cacheEntry{snapshot: snapshot, at: r.now()}
		r.mu.Unlock()
	}()
}

func (r *Reader) read(ctx context.Context, carID int) (Snapshot, error) {
	timeout := r.timeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < timeout {
			timeout = remaining
		}
	}
	if timeout <= 0 {
		return Snapshot{}, errNoRetainedState
	}

	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", r.addr)
	if err != nil {
		return Snapshot{}, err
	}
	defer conn.Close()
	overallDeadline := time.Now().Add(timeout)
	if err := conn.SetDeadline(overallDeadline); err != nil {
		return Snapshot{}, err
	}

	clientID := fmt.Sprintf(
		"xtesla-status-%d-%d",
		os.Getpid(),
		time.Now().UnixNano(),
	)
	if err := writeConnect(conn, clientID, r.username, r.password); err != nil {
		return Snapshot{}, err
	}
	header, payload, err := readPacket(conn)
	if err != nil {
		return Snapshot{}, err
	}
	if header>>4 != packetTypeConnack || len(payload) < 2 || payload[1] != 0 {
		return Snapshot{}, errors.New("mqtt connection rejected")
	}

	sentryTopic := fmt.Sprintf("teslamate/cars/%d/sentry_mode", carID)
	climateTopic := fmt.Sprintf("teslamate/cars/%d/is_climate_on", carID)
	if err := writeSubscribe(conn, []string{sentryTopic, climateTopic}); err != nil {
		return Snapshot{}, err
	}

	var snapshot Snapshot
	foundState := false
	for snapshot.SentryMode == nil || snapshot.ClimateOn == nil {
		header, payload, err = readPacket(conn)
		if err != nil {
			if errors.Is(err, io.EOF) || isTimeout(err) {
				break
			}
			return snapshot, err
		}
		switch header >> 4 {
		case packetTypeSuback:
			continue
		case packetTypePublish:
			topic, value, err := parsePublish(header, payload)
			if err != nil {
				return snapshot, err
			}
			switch topic {
			case sentryTopic:
				snapshot.SentryMode = parseBool(value)
			case climateTopic:
				snapshot.ClimateOn = parseBool(value)
			}
			if !foundState && (snapshot.SentryMode != nil || snapshot.ClimateOn != nil) {
				foundState = true
				quietDeadline := time.Now().Add(250 * time.Millisecond)
				if quietDeadline.After(overallDeadline) {
					quietDeadline = overallDeadline
				}
				if err := conn.SetReadDeadline(quietDeadline); err != nil {
					return snapshot, err
				}
			}
		}
	}
	if snapshot.SentryMode == nil && snapshot.ClimateOn == nil {
		return Snapshot{}, errNoRetainedState
	}
	return snapshot, nil
}

func writeConnect(w io.Writer, clientID, username, password string) error {
	var payload bytes.Buffer
	payload.Write(encodeString("MQTT"))
	payload.WriteByte(4)
	flags := byte(0x02)
	if username != "" {
		flags |= 0x80
		if password != "" {
			flags |= 0x40
		}
	}
	payload.WriteByte(flags)
	payload.Write([]byte{0, 30})
	payload.Write(encodeString(clientID))
	if username != "" {
		payload.Write(encodeString(username))
		if password != "" {
			payload.Write(encodeString(password))
		}
	}
	return writePacket(w, packetTypeConnect<<4, payload.Bytes())
}

func writeSubscribe(w io.Writer, topics []string) error {
	var payload bytes.Buffer
	payload.Write([]byte{0, 1})
	for _, topic := range topics {
		payload.Write(encodeString(topic))
		payload.WriteByte(0)
	}
	return writePacket(w, packetHeaderSubscribe, payload.Bytes())
}

func writePacket(w io.Writer, header byte, payload []byte) error {
	packet := make([]byte, 0, 1+4+len(payload))
	packet = append(packet, header)
	packet = append(packet, encodeRemainingLength(len(payload))...)
	packet = append(packet, payload...)
	_, err := w.Write(packet)
	return err
}

func readPacket(r io.Reader) (byte, []byte, error) {
	var header [1]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	length, err := readRemainingLength(r)
	if err != nil {
		return 0, nil, err
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return header[0], payload, nil
}

func encodeRemainingLength(length int) []byte {
	encoded := make([]byte, 0, 4)
	for {
		digit := byte(length % 128)
		length /= 128
		if length > 0 {
			digit |= 0x80
		}
		encoded = append(encoded, digit)
		if length == 0 {
			return encoded
		}
	}
}

func readRemainingLength(r io.Reader) (int, error) {
	multiplier := 1
	value := 0
	for i := 0; i < 4; i++ {
		var digit [1]byte
		if _, err := io.ReadFull(r, digit[:]); err != nil {
			return 0, err
		}
		value += int(digit[0]&127) * multiplier
		if digit[0]&128 == 0 {
			return value, nil
		}
		multiplier *= 128
	}
	return 0, errors.New("invalid mqtt remaining length")
}

func encodeString(value string) []byte {
	encoded := make([]byte, 2+len(value))
	binary.BigEndian.PutUint16(encoded, uint16(len(value)))
	copy(encoded[2:], value)
	return encoded
}

func parsePublish(header byte, payload []byte) (string, []byte, error) {
	if len(payload) < 2 {
		return "", nil, errors.New("invalid mqtt publish")
	}
	topicLen := int(binary.BigEndian.Uint16(payload[:2]))
	offset := 2 + topicLen
	if topicLen <= 0 || offset > len(payload) {
		return "", nil, errors.New("invalid mqtt publish topic")
	}
	qos := (header >> 1) & 0x03
	if qos > 0 {
		offset += 2
	}
	if offset > len(payload) {
		return "", nil, errors.New("invalid mqtt publish payload")
	}
	return string(payload[2 : 2+topicLen]), payload[offset:], nil
}

func parseBool(value []byte) *bool {
	switch strings.ToLower(strings.TrimSpace(string(value))) {
	case "true", "1", "on", "yes":
		result := true
		return &result
	case "false", "0", "off", "no":
		result := false
		return &result
	default:
		return nil
	}
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
