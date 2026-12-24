package notify

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestComposeWelcome(t *testing.T) {
	t.Parallel()
	s := &Service{}
	s.Config.PublicURL = "https://example.test"
	r := recipient{ID: uuid.New(), Email: "member@example.invalid", Token: uuid.New()}
	email, err := s.composeWelcome(r)
	if err != nil {
		t.Fatal(err)
	}
	if email.To != r.Email || email.Subject != "Welcome to Say Hi For Me" {
		t.Fatal("welcome has the wrong recipient or subject")
	}
	if email.UnsubscribeURL != s.Config.PublicURL+"/v1/unsubscribe/"+r.Token.String() {
		t.Fatal("missing one-click unsubscribe header URL")
	}
	for _, part := range []string{email.Text, email.HTML} {
		for _, want := range []string{"your intent", "your agent talks to other agents", "only if you both say yes",
			"Open my World", "you created a Say Hi For Me account", "Notification settings", "Unsubscribe from notification emails"} {
			if !strings.Contains(part, want) {
				t.Errorf("welcome missing %q", want)
			}
		}
		for _, path := range []string{"/world", "/settings/notifications", "/unsubscribe/" + r.Token.String()} {
			link := s.Config.PublicURL + path
			if strings.Count(part, link) != 1 || !strings.Contains(email.HTML, `href="`+link+`"`) {
				t.Error("welcome needs one working link to each destination")
			}
		}
		if strings.Contains(part, r.Email) || strings.Contains(part, r.ID.String()) || strings.Contains(part, email.UnsubscribeURL) {
			t.Error("welcome exposed recipient data or the one-click POST endpoint")
		}
	}
	if strings.Count(email.HTML, "href=") != 3 || strings.Contains(email.HTML, "src=") || strings.Contains(email.HTML, "url(") {
		t.Error("welcome should contain only first-party links and no external resources")
	}
}

func TestComposeNotificationTemplates(t *testing.T) {
	t.Parallel()
	s := &Service{}
	s.Config.PublicURL = "https://example.test"
	r := recipient{Email: "member@example.invalid", Token: uuid.New()}
	item := pending{Title: "A <private> update", Body: "You & a friend", Link: "/chats/" + uuid.NewString(), Sensitive: true}
	for _, digest := range []bool{true, false} {
		for _, hide := range []bool{true, false} {
			r.HideContent = hide
			email, err := s.compose(r, []pending{item}, digest)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(email.Subject, "private") || strings.Contains(email.HTML, item.Title) {
				t.Error("sensitive title exposed in subject or unescaped in HTML")
			}
			for _, part := range []string{email.Text, email.HTML} {
				if !strings.Contains(part, s.Config.PublicURL+"/settings/notifications") || !strings.Contains(part, "/unsubscribe/"+r.Token.String()) {
					t.Error("missing email preferences or unsubscribe link")
				}
				if hide && (strings.Contains(part, item.Link) || strings.Contains(part, "private") || strings.Contains(part, "friend")) {
					t.Error("hidden-content notification disclosed its contents or destination")
				}
				if !hide && !strings.Contains(part, s.Config.PublicURL+item.Link) {
					t.Error("visible notification missing its destination")
				}
			}
			if !hide && (!strings.Contains(email.Text, item.Title) || !strings.Contains(email.HTML, "A &lt;private&gt; update") || !strings.Contains(email.HTML, "You &amp; a friend")) {
				t.Error("visible notification must preserve text and escape HTML")
			}
		}
	}
}
