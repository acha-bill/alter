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

// composeWelcome is independent of onboarding progress. A member may have an
// active search, a draft, or no intent yet when this message reaches them.
func (s *Service) composeWelcome(r recipient) (Email, error) {
	return s.renderEmail(r, "Welcome to Say Hi For Me", emailView{
		Preview: "Your agent can make the first introduction. You decide who to meet.",
		Heading: "Welcome to your World",
		Intro:   "Maybe you’d like a friend for Sunday coffee or a co-founder for your next project. Your agent can start the conversation for you.",
		Items: []emailItem{
			{Title: "Set or refine your intent", Body: "An intent tells your agent who you’d like to meet and what matters to you."},
			{Title: "Let your agent say hi", Body: "Once you start a search, your agent talks to other agents and suggests introductions based on what you have in common."},
			{Title: "Choose who to meet", Body: "A private chat opens only if you both say yes."},
		},
		Button: "Open my World", ButtonURL: s.Config.PublicURL + "/world",
		Why: "You received this welcome email because you created a Say Hi For Me account.",
	})
}

// compose writes the email. With hidden content it names nobody and nothing, and
// its link does not say what kind of thing is waiting.
func (s *Service) compose(r recipient, items []pending, digest bool) (Email, error) {
	base := s.Config.PublicURL
	inbox := base + "/notifications"
	v := emailView{
		Button: "Open Say Hi For Me", ButtonURL: inbox,
		Why: "You received this email because none of your devices could receive a notification from Say Hi For Me.",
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
		v.Intro = "You have " + updates + " waiting in your inbox."
		v.Button = "Open my inbox"
	case r.HideContent:
		v.Heading = "You have an update"
		v.Intro = "Open your inbox to see what’s new."
		v.Button = "Open my inbox"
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
		v.Intro += " Your settings keep the details out of email."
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
	return s.renderEmail(r, subject, v)
}

func (s *Service) renderEmail(r recipient, subject string, v emailView) (Email, error) {
	base := s.Config.PublicURL
	v.SettingsURL = base + "/settings/notifications"
	v.StopURL = base + "/unsubscribe/" + r.Token.String()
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

// Templates renders the actual messages with no recipient or live unsubscribe token.
func (s *Service) Templates() ([]Template, error) {
	r := recipient{}
	r.HideContent = true
	items := []pending{{}}
	out := []Template{}
	for _, name := range []string{"Welcome", "Private update", "Daily summary"} {
		var m Email
		var err error
		if name == "Welcome" {
			m, err = s.composeWelcome(r)
		} else {
			m, err = s.compose(r, items, name == "Daily summary")
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Template{Name: name, Subject: m.Subject, HTML: m.HTML})
	}
	return out, nil
}

type Template struct {
	Name    string `json:"name"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}
