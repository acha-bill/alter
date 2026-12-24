package notify

import (
	"bytes"
	_ "embed"
	"fmt"
	html "html/template"
	text "text/template"
)

//go:embed email.html
var htmlSource string

//go:embed email.txt
var textSource string

var (
	htmlEmail = html.Must(html.New("email").Parse(htmlSource))
	textEmail = text.Must(text.New("email").Parse(textSource))
)

type emailItem struct{ Title, Body, URL string }

type emailView struct {
	Preview, Heading, Intro string
	Items                   []emailItem
	Button, ButtonURL       string
	Why                     string
	SettingsURL, StopURL    string
}

// compose writes the email. With hidden content it names nobody and nothing, and
// its link does not say what kind of thing is waiting.
func (s *Service) compose(r recipient, items []pending, digest bool) (Email, error) {
	base := s.Config.PublicURL
	inbox := base + "/notifications"
	v := emailView{
		Button: "Open Say Hi For Me", ButtonURL: inbox,
		Why:         "You get this email because you turned on email notifications in Say Hi For Me.",
		SettingsURL: base + "/settings/notifications", StopURL: base + "/unsubscribe/" + r.Token.String(),
	}
	updates := "1 update"
	if len(items) != 1 {
		updates = fmt.Sprintf("%d updates", len(items))
	}
	subject := "You have an update on Say Hi For Me"
	switch {
	case digest:
		subject = "Your daily summary: " + updates
		v.Heading = "Your daily summary"
		v.Intro = "Here is what is waiting for you on Say Hi For Me."
		if r.HideContent {
			v.Intro = "You have " + updates + " waiting on Say Hi For Me."
		}
	case r.HideContent:
		v.Heading = "You have an update"
		v.Intro = "Something new is waiting for you on Say Hi For Me."
	default:
		v.Heading = items[0].Title
		v.Intro = items[0].Body
		v.ButtonURL = base + items[0].Link
		if !items[0].Sensitive {
			subject = items[0].Title
		}
	}
	v.Preview = v.Intro
	if r.HideContent {
		v.Intro += " We leave the details out of email because your settings keep them private."
	} else if !digest && items[0].Sensitive {
		v.Preview = "Open Say Hi For Me to read it."
	} else if digest {
		for _, p := range items[:min(len(items), digestItems)] {
			v.Items = append(v.Items, emailItem{p.Title, p.Body, base + p.Link})
		}
		if more := len(items) - digestItems; more > 0 {
			v.Items = append(v.Items, emailItem{Title: fmt.Sprintf("And %d more on Say Hi For Me", more), URL: inbox})
		}
	}
	var h, t bytes.Buffer
	if err := htmlEmail.Execute(&h, v); err != nil {
		return Email{}, err
	}
	if err := textEmail.Execute(&t, v); err != nil {
		return Email{}, err
	}
	return Email{To: r.Email, Subject: oneLine(subject), HTML: h.String(), Text: t.String(),
		UnsubscribeURL: base + "/v1/unsubscribe/" + r.Token.String()}, nil
}
