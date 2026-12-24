package config

import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
)

// WebPush holds the VAPID key pair. Only PublicKey may leave the server.
type WebPush struct {
	PublicKey, PrivateKey, Subject string
}

func (w WebPush) Enabled() bool { return w.PublicKey != "" && w.PrivateKey != "" && w.Subject != "" }

func webPushConfig(get func(string) string) (WebPush, error) {
	w := WebPush{PublicKey: get("WEB_PUSH_PUBLIC_KEY"), PrivateKey: get("WEB_PUSH_PRIVATE_KEY"), Subject: get("WEB_PUSH_SUBJECT")}
	if w == (WebPush{}) {
		return w, nil
	}
	if !w.Enabled() {
		return WebPush{}, errors.New("set WEB_PUSH_PUBLIC_KEY, WEB_PUSH_PRIVATE_KEY and WEB_PUSH_SUBJECT together")
	}
	subject, err := url.Parse(w.Subject)
	if err != nil || !strings.HasPrefix(w.Subject, "https://") || subject.Hostname() == "" || subject.User != nil || strings.ContainsAny(w.Subject, "?#") {
		return WebPush{}, errors.New("WEB_PUSH_SUBJECT must be a public HTTPS contact URL without credentials, query or fragment")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(w.PrivateKey)
	if err != nil || len(w.PrivateKey) != 43 {
		return WebPush{}, errors.New("WEB_PUSH_PRIVATE_KEY must be an unpadded base64url P-256 private key")
	}
	key, err := ecdh.P256().NewPrivateKey(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()) != w.PublicKey {
		return WebPush{}, errors.New("WEB_PUSH_PUBLIC_KEY and WEB_PUSH_PRIVATE_KEY must be a matching P-256 pair")
	}
	return w, nil
}
