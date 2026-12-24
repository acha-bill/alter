// Run from the repo root with go test infra/auth/templates_test.go.
package auth

import (
	"html"
	"html/template"
	"os"
	"strings"
	"testing"
)

func TestAuthMail(t *testing.T) {
	compose, err := os.ReadFile("../../compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const link = "https://auth.example.test/auth/v1/verify?token=synthetic&type=signup&redirect_to=https%3A%2F%2Fexample.test"
	const otp = "012345"
	for _, name := range []string{
		"confirmation", "recovery", "invite", "magic_link", "email_change", "reauthentication",
		"password_changed_notification", "email_changed_notification", "identity_linked_notification", "identity_unlinked_notification",
	} {
		t.Run(name, func(t *testing.T) {
			key := strings.ToUpper(name)
			config := string(compose)
			if !strings.Contains(config, "GOTRUE_MAILER_TEMPLATES_"+key+": http://auth-templates:8080/"+name+".html") ||
				!strings.Contains(config, "GOTRUE_MAILER_SUBJECTS_"+key+": ") {
				t.Error("missing template or subject in compose")
			}
			data := map[string]string{}
			switch {
			case strings.HasSuffix(name, "_notification"):
				if !strings.Contains(config, "GOTRUE_MAILER_NOTIFICATIONS_"+strings.TrimSuffix(key, "_NOTIFICATION")+"_ENABLED: \"true\"") {
					t.Error("security notification disabled")
				}
				if strings.HasPrefix(name, "identity_") {
					data["Provider"] = "google"
				}
			case name == "reauthentication":
				data["Token"] = otp
			default:
				data["ConfirmationURL"] = link
				if name == "email_change" {
					data["NewEmail"] = "new@example.test"
				}
			}
			tpl, err := template.ParseFiles("templates/" + name + ".html")
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err := tpl.Option("missingkey=error").Execute(&out, data); err != nil {
				t.Fatal(err)
			}
			body := html.UnescapeString(out.String())
			if !strings.Contains(body, "Say Hi For Me") || strings.Contains(body, "src=") || strings.Contains(body, "url(") {
				t.Error("expected a branded message without external assets")
			}
			if _, ok := data["ConfirmationURL"]; ok {
				if strings.Count(body, "href=") != 1 || !strings.Contains(body, `href="`+link+`"`) {
					t.Error("expected only GoTrue’s original action URL")
				}
			} else if strings.Contains(body, "href=") {
				t.Error("codes and security notices should contain no links")
			}
			if strings.Contains(body, otp) != (name == "reauthentication") {
				t.Error("only reauthentication should display a code")
			}
		})
	}
}
