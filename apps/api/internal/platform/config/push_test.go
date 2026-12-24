package config

import (
	"strings"
	"testing"

	webpush "github.com/SherClockHolmes/webpush-go"
)

func TestWebPushConfig(t *testing.T) {
	m := production()
	c, err := From(env(m))
	if err != nil || c.WebPush.Enabled() {
		t.Fatal("push should default to off")
	}
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	m["WEB_PUSH_PUBLIC_KEY"], m["WEB_PUSH_PRIVATE_KEY"], m["WEB_PUSH_SUBJECT"] = public, private, "https://sayhiforme.com"
	if c, err = From(env(m)); err != nil || !c.WebPush.Enabled() {
		t.Fatal("expected valid push configuration", err)
	}
	for k, v := range map[string]string{"WEB_PUSH_PUBLIC_KEY": "", "WEB_PUSH_PRIVATE_KEY": "invalid", "WEB_PUSH_SUBJECT": "http://invalid.example"} {
		old := m[k]
		m[k] = v
		if _, err := From(env(m)); err == nil || strings.Contains(err.Error(), private) || strings.Contains(err.Error(), public) {
			t.Fatalf("invalid or unsafe error for %s", k)
		}
		m[k] = old
	}
	_, m["WEB_PUSH_PUBLIC_KEY"], err = webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = From(env(m)); err == nil {
		t.Fatal("mismatched VAPID key pair was accepted")
	}
}
