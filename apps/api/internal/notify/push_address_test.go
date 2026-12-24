package notify

import (
	"context"
	"testing"
)

func TestPushServiceAddresses(t *testing.T) {
	for _, host := range []string{"web.push.apple.com", "fcm.googleapis.com", "updates.push.services.mozilla.com", "wns2-us.notify.windows.com"} {
		if !validEndpoint("https://" + host + "/subscription") {
			t.Errorf("unexpected rejection for %s", host)
		}
	}
	for _, address := range []string{"127.0.0.1:443", "[::1]:443", "[::ffff:10.0.0.3]:443", "169.254.169.254:443", "[fc00::1]:443", "100.100.100.200:443", "8.8.8.8:80"} {
		if publicPushAddress(context.Background(), "tcp", address, nil) == nil {
			t.Errorf("unsafe destination %s", address)
		}
	}
	if publicPushAddress(context.Background(), "tcp", "8.8.8.8:443", nil) != nil {
		t.Fatal("rejected public HTTPS destination")
	}
}
