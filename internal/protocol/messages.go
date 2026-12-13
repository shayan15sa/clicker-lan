package protocol

import (
	"bufio"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
)

const (
	ProtocolVersion      = 1
	DefaultDiscoveryPort = 41720
	DefaultServerPort    = 41721
)

// MessageType identifies the TCP wire message type.
type MessageType string

const (
	MsgHello         MessageType = "hello"
	MsgAuthChallenge MessageType = "auth_challenge"
	MsgAuthResponse  MessageType = "auth_response"
	MsgAuthOK        MessageType = "auth_ok"
	MsgAuthErr       MessageType = "auth_err"
	MsgEvent         MessageType = "event"
	MsgPing          MessageType = "ping"
	MsgPong          MessageType = "pong"
)

// EventKind identifies the type of input event.
type EventKind string

const (
	EventKey    EventKind = "key"
	EventScroll EventKind = "scroll"
)

// KeyAction represents a key or mouse button state transition.
type KeyAction string

const (
	ActionDown KeyAction = "down"
	ActionUp   KeyAction = "up"
	ActionTap  KeyAction = "tap"
)

// InputEvent is a platform-independent input event sent from client to server.
type InputEvent struct {
	Kind   EventKind `json:"kind"`
	Key    Key       `json:"key,omitempty"`
	Action KeyAction `json:"action,omitempty"`
	DeltaX int32     `json:"delta_x,omitempty"`
	DeltaY int32     `json:"delta_y,omitempty"`
	Seq    uint64    `json:"seq,omitempty"`
	Device string    `json:"device,omitempty"`
}

// Message is the JSON envelope sent over TCP (newline-delimited).
type Message struct {
	Type    MessageType `json:"type"`
	Version int         `json:"version,omitempty"`
	Client  string      `json:"client,omitempty"`
	Nonce   string      `json:"nonce,omitempty"`
	HMAC    string      `json:"hmac,omitempty"`
	Error   string      `json:"error,omitempty"`
	Event   *InputEvent `json:"event,omitempty"`
}

// DiscoveryPacket is exchanged over UDP for LAN auto-discovery.
type DiscoveryPacket struct {
	Magic        string `json:"magic"`
	Type         string `json:"type"` // "discover" or "announce"
	Version      int    `json:"version"`
	Name         string `json:"name,omitempty"`
	OS           string `json:"os,omitempty"`
	TCPPort      int    `json:"tcp_port,omitempty"`
	AuthRequired bool   `json:"auth_required,omitempty"`
	ServerID     string `json:"server_id,omitempty"`
}

const DiscoveryMagic = "CLICKER_LAN_V1"

// WriteMessage writes a single newline-delimited JSON message.
func WriteMessage(w io.Writer, msg Message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = w.Write(data)
	return err
}

// ReadMessage reads a single newline-delimited JSON message from a buffered reader.
func ReadMessage(r *bufio.Reader) (Message, error) {
	line, err := r.ReadBytes('\n')
	if err != nil {
		return Message{}, err
	}
	var msg Message
	if err := json.Unmarshal(line, &msg); err != nil {
		return Message{}, fmt.Errorf("invalid message json: %w", err)
	}
	return msg, nil
}

// GenerateNonce creates a random 16-byte hex-encoded challenge nonce.
func GenerateNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ComputeAuthHMAC computes the hex HMAC-SHA256 over the challenge nonce using secret.
func ComputeAuthHMAC(secret, nonce string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyAuthHMAC verifies a hex-encoded HMAC-SHA256 response in constant time.
func VerifyAuthHMAC(secret, nonce, responseHex string) bool {
	got, err := hex.DecodeString(responseHex)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(nonce))
	expected := mac.Sum(nil)
	return hmac.Equal(got, expected)
}
