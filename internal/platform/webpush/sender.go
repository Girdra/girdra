package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"go.girdra.dev/girdra/internal/push"
	"go.girdra.dev/girdra/internal/settings"
)

type Sender struct {
	runtime *settings.Controller
	client  *http.Client
}

func NewSender(runtime *settings.Controller) *Sender {
	return &Sender{
		runtime: runtime,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

type message struct {
	Title          string `json:"title"`
	Body           string `json:"body"`
	Route          string `json:"route,omitempty"`
	NotificationID string `json:"notificationId,omitempty"`
}

func (s *Sender) Send(
	ctx context.Context,
	subscription push.Subscription,
	title, body, route, id string,
) error {
	state := s.runtime.Current()
	if state == nil || !state.State.Settings.WebPushEnabled {
		return errors.New("web push disabled")
	}

	value := state.State.Settings

	payload, err := json.Marshal(
		message{Title: title, Body: body, Route: route, NotificationID: id},
	)
	if err != nil {
		return err
	}

	encrypted, err := encrypt(payload, subscription.P256DH, subscription.Auth)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		subscription.Endpoint,
		bytes.NewReader(encrypted),
	)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "86400")

	headers, err := vapidHeaders(
		subscription.Endpoint,
		value.WebPushSubject,
		value.WebPushPublicKey,
		value.WebPushPrivateKey,
	)
	if err != nil {
		return err
	}

	for key, val := range headers {
		req.Header.Set(key, val)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &HTTPError{Status: resp.StatusCode}
	}

	return nil
}

type HTTPError struct{ Status int }

func (e *HTTPError) Error() string { return "web push HTTP status " + http.StatusText(e.Status) }

func decode(value string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(value); err == nil {
		return b, nil
	}

	return base64.URLEncoding.DecodeString(value)
}

func derive(secret, salt, info []byte, length int) ([]byte, error) {
	return hkdf.Key(sha256.New, secret, salt, string(info), length)
}

func encrypt(payload []byte, receiverKey, authKey string) ([]byte, error) {
	authSecret, err := decode(authKey)
	if err != nil {
		return nil, err
	}

	receiver, err := decode(receiverKey)
	if err != nil {
		return nil, err
	}

	receiverPub, err := ecdh.P256().NewPublicKey(receiver)
	if err != nil {
		return nil, errors.New("invalid web push public key")
	}

	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	sender := private.PublicKey().Bytes()

	shared, err := private.ECDH(receiverPub)
	if err != nil {
		return nil, err
	}

	info := append([]byte("WebPush: info\x00"), receiver...)
	info = append(info, sender...)

	ikm, err := derive(shared, authSecret, info, 32)
	if err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}

	cek, err := derive(ikm, salt, []byte("Content-Encoding: aes128gcm\x00"), 16)
	if err != nil {
		return nil, err
	}

	nonce, err := derive(ikm, salt, []byte("Content-Encoding: nonce\x00"), 12)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext := append(append([]byte{}, payload...), 2)
	recordSize := uint32(4096)

	// RFC 8188 stores the sender key length in a single byte of the header.
	if len(sender) > math.MaxUint8 {
		return nil, errors.New("web push sender key too large")
	}

	maxPlaintext := int(recordSize) - 16 - 4 - 1 - len(sender) - gcm.Overhead()
	if len(plaintext) > maxPlaintext {
		return nil, errors.New("web push payload too large")
	}

	plaintext = append(plaintext, make([]byte, maxPlaintext-len(plaintext))...)
	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)
	result := bytes.NewBuffer(salt)

	var rs [4]byte
	binary.BigEndian.PutUint32(rs[:], recordSize)
	result.Write(rs[:])
	//nolint:gosec // G115: len(sender) is bounded above by math.MaxUint8.
	result.WriteByte(byte(len(sender)))
	result.Write(sender)
	result.Write(ciphertext)

	return result.Bytes(), nil
}

func vapidSubject(subject string) string {
	subject = strings.TrimSpace(subject)
	if strings.HasPrefix(subject, "https:") ||
		strings.HasPrefix(subject, "mailto:") {
		return subject
	}

	return "mailto:" + subject
}

func vapidHeaders(
	endpoint, subject, publicKey, privateKey string,
) (map[string]string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}

	privBytes, err := decode(privateKey)
	if err != nil {
		return nil, err
	}

	if len(privBytes) != 32 {
		return nil, errors.New("invalid VAPID private key")
	}

	pubBytes, err := decode(publicKey)
	if err != nil {
		return nil, err
	}

	if len(pubBytes) != 65 {
		return nil, errors.New("invalid VAPID public key")
	}

	curve := elliptic.P256()
	// The VAPID library format stores the raw scalar.
	key, err := ecdsa.ParseRawPrivateKey(curve, privBytes)
	if err != nil {
		return nil, errors.New("invalid VAPID private key")
	}

	signer, err := jwt.NewECDSASigner(jwt.ES256, key)
	if err != nil {
		return nil, err
	}

	claims := jwt.RegisteredClaims{
		Audience:  jwt.Audience{parsed.Scheme + "://" + parsed.Host},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(12 * time.Hour).Truncate(time.Second)),
		Subject:   vapidSubject(subject),
	}

	compact, err := jwt.Sign(claims, signer)
	if err != nil {
		return nil, err
	}

	return map[string]string{
		"Authorization": "vapid t=" + compact + ", k=" + base64.RawURLEncoding.EncodeToString(
			pubBytes,
		),
	}, nil
}
