package handlers

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

type LegacyMail struct {
	Address, From, Username, Password, BaseURL, AppName string
	StartTLS, ImplicitTLS                               bool
	Templates                                           LegacyMailTemplates
}

type legacyMailMessage struct {
	Subject, Body, ReplyTo string
	HTML                   bool
}

func (settings LegacyMail) Enabled() bool {
	_, _, addrErr := net.SplitHostPort(settings.Address)
	_, fromErr := legacyMailAddress(settings.From)
	base, urlErr := url.Parse(settings.BaseURL)
	return addrErr == nil && fromErr == nil && urlErr == nil && base.Host != "" &&
		(base.Scheme == "https" || base.Scheme == "http") && base.User == nil && base.RawQuery == "" && base.Fragment == ""
}

func legacyMailAddress(address string) (string, error) {
	if strings.ContainsAny(address, "\r\n") {
		return "", errors.New("invalid email address")
	}
	parsed, err := mail.ParseAddress(address)
	if err != nil {
		return "", err
	}
	return parsed.Address, nil
}

func (settings LegacyMail) send(ctx context.Context, address string, message legacyMailMessage) {
	if !settings.Enabled() || address == "" {
		return
	}
	if err := settings.deliver(ctx, address, message); err != nil {
		log.Printf("[legacy-mail] delivery failed (%T)", err)
	}
}

func (settings LegacyMail) deliver(ctx context.Context, address string, message legacyMailMessage) error {
	to, err := legacyMailAddress(address)
	if err != nil {
		return err
	}
	from, err := legacyMailAddress(settings.From)
	if err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(settings.Address)
	if err != nil {
		return err
	}
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", settings.Address)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	if settings.ImplicitTLS {
		conn = tls.Client(conn, tlsConfig)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if settings.StartTLS && !settings.ImplicitTLS {
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if settings.Username != "" {
		if _, ok := client.TLSConnectionState(); !ok {
			return errors.New("SMTP authentication requires TLS")
		}
		err = client.Auth(smtp.PlainAuth("", settings.Username, settings.Password, host))
		if err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	contentType := "text/plain"
	if message.HTML {
		contentType = "text/html"
	}
	var replyTo string
	if address, err := legacyMailAddress(message.ReplyTo); err == nil {
		replyTo = "Reply-To: <" + address + ">\r\n"
	}
	subject := mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(message.Subject), " "))
	_, err = fmt.Fprintf(writer, "From: <%s>\r\nTo: <%s>\r\n%sSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n",
		from, to, replyTo, subject, contentType)
	if err != nil {
		return err
	}
	body := quotedprintable.NewWriter(writer)
	if _, err := body.Write([]byte(message.Body)); err != nil {
		return err
	}
	if err := body.Close(); err != nil {
		return err
	}
	return writer.Close()
}

func (settings LegacyMail) link(route, token string) string {
	return strings.TrimRight(settings.BaseURL, "/") + "/#/" + route + "/" + url.PathEscape(token)
}
