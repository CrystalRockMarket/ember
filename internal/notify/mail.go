// Package notify sends Ember's emails through your SMTP server.
package notify

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"html"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/CrystalRockMarket/ember/internal/config"
)

// Send emails a plain-text body (and a simple branded HTML version).
func Send(cfg *config.Config, subject, body string) error {
	m := cfg.Mail
	if !m.Enabled {
		return fmt.Errorf("mail.enabled = false")
	}
	if m.Host == "" || len(m.To) == 0 || m.From == "" {
		return fmt.Errorf("mail needs host, from and to set in /etc/ember/ember.toml")
	}
	host, _ := os.Hostname()
	subject = fmt.Sprintf("[Ember · %s] %s", host, subject)
	msg := build(m.From, m.To, subject, body)
	addr := net.JoinHostPort(m.Host, fmt.Sprint(m.Port))
	tlsCfg := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}

	var c *smtp.Client
	var err error
	switch m.Security {
	case "tls":
		conn, derr := tls.DialWithDialer(&net.Dialer{Timeout: 20 * time.Second}, "tcp", addr, tlsCfg)
		if derr != nil {
			return derr
		}
		c, err = smtp.NewClient(conn, m.Host)
	default:
		conn, derr := net.DialTimeout("tcp", addr, 20*time.Second)
		if derr != nil {
			return derr
		}
		c, err = smtp.NewClient(conn, m.Host)
		if err == nil && m.Security == "starttls" {
			if ok, _ := c.Extension("STARTTLS"); !ok {
				c.Close()
				return fmt.Errorf("%s does not offer STARTTLS (set mail.security = \"tls\" or \"none\")", m.Host)
			}
			err = c.StartTLS(tlsCfg)
		}
	}
	if err != nil {
		return err
	}
	defer c.Close()
	if m.Username != "" {
		if ok, _ := c.Extension("AUTH"); ok {
			if err := c.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
				return fmt.Errorf("smtp auth: %w", err)
			}
		}
	}
	if err := c.Mail(m.From); err != nil {
		return err
	}
	for _, to := range m.To {
		if err := c.Rcpt(to); err != nil {
			return fmt.Errorf("rcpt %s: %w", to, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func build(from string, to []string, subject, body string) []byte {
	b := make([]byte, 12)
	rand.Read(b)
	boundary := "ember-" + hex.EncodeToString(b)
	domain := "localhost"
	if i := strings.LastIndex(from, "@"); i >= 0 {
		domain = strings.Trim(from[i+1:], "> ")
	}
	var s strings.Builder
	fmt.Fprintf(&s, "From: Ember <%s>\r\n", strings.Trim(from, "<>"))
	fmt.Fprintf(&s, "To: %s\r\n", strings.Join(to, ", "))
	fmt.Fprintf(&s, "Subject: %s\r\n", mimeHeader(subject))
	fmt.Fprintf(&s, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&s, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(b), domain)
	s.WriteString("MIME-Version: 1.0\r\nX-Mailer: Ember by Kituwa\r\n")
	fmt.Fprintf(&s, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	part := func(ctype, content string) {
		fmt.Fprintf(&s, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary, ctype)
		qp := quotedprintable.NewWriter(&s)
		qp.Write([]byte(strings.ReplaceAll(content, "\n", "\r\n")))
		qp.Close()
		s.WriteString("\r\n")
	}
	part("text/plain", body)
	part("text/html", toHTML(subject, body))
	fmt.Fprintf(&s, "--%s--\r\n", boundary)
	return []byte(s.String())
}

func mimeHeader(s string) string {
	for _, r := range s {
		if r > 127 {
			return "=?UTF-8?Q?" + strings.ReplaceAll(qpHeader(s), " ", "_") + "?="
		}
	}
	return s
}

func qpHeader(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == ' ' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "=%02X", c)
		}
	}
	return b.String()
}

// toHTML renders the plain report with Ember's brand colours. Lines that
// start with "## " become section headings; everything else is preformatted.
func toHTML(subject, body string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html><body style="margin:0;background:#171817;padding:24px;font-family:system-ui,-apple-system,Segoe UI,sans-serif;color:#f4ebe0">`)
	b.WriteString(`<div style="max-width:720px;margin:auto;background:#20211f;border:1px solid #42413a;border-radius:16px;overflow:hidden">`)
	b.WriteString(`<div style="padding:18px 22px;border-bottom:1px solid #42413a"><span style="color:#fa805b;font:700 12px ui-monospace,monospace;letter-spacing:.2em">EMBER BY KITUWA</span>`)
	fmt.Fprintf(&b, `<div style="font-size:20px;font-weight:700;margin-top:6px">%s</div></div><div style="padding:8px 22px 22px">`, html.EscapeString(subject))
	inPre := false
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "## ") {
			if inPre {
				b.WriteString("</pre>")
				inPre = false
			}
			fmt.Fprintf(&b, `<h3 style="color:#fa805b;font-size:14px;letter-spacing:.06em;text-transform:uppercase;margin:22px 0 8px">%s</h3>`, html.EscapeString(l[3:]))
			continue
		}
		if !inPre {
			b.WriteString(`<pre style="white-space:pre-wrap;font:13px/1.55 ui-monospace,SFMono-Regular,Consolas,monospace;color:#f4ebe0;margin:0">`)
			inPre = true
		}
		b.WriteString(html.EscapeString(l) + "\n")
	}
	if inPre {
		b.WriteString("</pre>")
	}
	b.WriteString(`</div><div style="padding:14px 22px;border-top:1px solid #42413a;color:#c3b8ac;font-size:12px">Ember is beta software. Keep tested backups. Every action is in the audit log: <code>sudo ember audit tail</code></div></div></body></html>`)
	return b.String()
}
