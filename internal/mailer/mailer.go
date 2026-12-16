package mailer

import (
	"context"

	"github.com/AdventurerAmer/shortner/config"
	"gopkg.in/gomail.v2"
)

type Mailer struct {
	from   string
	dialer *gomail.Dialer
}

func New(cfg *config.Mailer) *Mailer {
	d := gomail.NewDialer(cfg.Host, *cfg.Port, cfg.Username, cfg.Password)
	return &Mailer{
		from:   cfg.From,
		dialer: d,
	}
}

type Message struct {
	To      string
	Subject string
	Body    string
}

func (m *Mailer) Send(ctx context.Context, mail Message) error {
	msg := gomail.NewMessage()
	msg.SetHeader("From", m.from)
	msg.SetHeader("To", mail.To)
	msg.SetHeader("Subject", mail.Subject)
	msg.SetBody("text/html", mail.Body)

	errCh := make(chan error)

	go func() {
		err := m.dialer.DialAndSend(msg)
		errCh <- err
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}
