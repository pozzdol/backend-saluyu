package mail

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http/httptest"
	netmail "net/mail"
	"strings"
	"testing"
)

// fakeSMTP accepts one message and returns everything the client sent.
func fakeSMTP(t *testing.T, cert *tls.Certificate) (string, <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	got := make(chan string, 1)
	go func() {
		var seen strings.Builder
		defer func() { got <- seen.String() }()
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { conn.Close() }()
		r := bufio.NewReader(conn)
		fmt.Fprint(conn, "220 fake\r\n")
		secure, data := false, false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			seen.WriteString(line)
			switch {
			case data:
				if line == ".\r\n" {
					data = false
					fmt.Fprint(conn, "250 ok\r\n")
				}
			case strings.HasPrefix(line, "EHLO") && cert != nil && !secure:
				fmt.Fprint(conn, "250-fake\r\n250 STARTTLS\r\n")
			case strings.HasPrefix(line, "EHLO"):
				fmt.Fprint(conn, "250-fake\r\n250 AUTH PLAIN\r\n")
			case strings.HasPrefix(line, "STARTTLS"):
				fmt.Fprint(conn, "220 go\r\n")
				conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*cert}})
				r, secure = bufio.NewReader(conn), true
			case strings.HasPrefix(line, "AUTH"):
				fmt.Fprint(conn, "235 ok\r\n")
			case strings.HasPrefix(line, "DATA"):
				data = true
				fmt.Fprint(conn, "354 go\r\n")
			case strings.HasPrefix(line, "QUIT"):
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	return l.Addr().String(), got
}

func TestSMTPSendsBothBodies(t *testing.T) {
	ts := httptest.NewTLSServer(nil)
	defer ts.Close()
	addr, got := fakeSMTP(t, &ts.TLS.Certificates[0])
	s := &SMTP{addr: addr, user: "me@gmail.test", password: "secret", from: "Saluyu <me@gmail.test>",
		tls: &tls.Config{InsecureSkipVerify: true}} // self-signed test certificate
	html := "<p>" + strings.Repeat("Halo é ", 100) + "</p>"
	if err := s.Send(context.Background(), Message{To: "you@example.test", Subject: "Atur ulang\r\nBcc: evil@example.test", Text: "Halo é", HTML: html}); err != nil {
		t.Fatal(err)
	}
	seen := <-got
	if !strings.Contains(seen, "AUTH PLAIN "+base64.StdEncoding.EncodeToString([]byte("\x00me@gmail.test\x00secret"))) {
		t.Fatal("wrong credentials")
	}
	if !strings.Contains(seen, "MAIL FROM:<me@gmail.test>") || !strings.Contains(seen, "RCPT TO:<you@example.test>") {
		t.Fatal("wrong envelope")
	}
	_, raw, _ := strings.Cut(seen, "DATA\r\n")
	msg, err := netmail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Bcc") != "" {
		t.Fatal("subject injected a header")
	}
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	for _, want := range []string{"Halo é", html} {
		p, err := mr.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, p))
		if err != nil || string(body) != want {
			t.Fatalf("body = %q, %v", body, err)
		}
	}
}

func TestSMTPRefusesPlainText(t *testing.T) {
	addr, got := fakeSMTP(t, nil)
	s := &SMTP{addr: addr, user: "me@gmail.test", password: "secret", from: "me@gmail.test"}
	if err := s.Send(context.Background(), Message{To: "you@example.test"}); err == nil {
		t.Fatal("sent without TLS")
	}
	if strings.Contains(<-got, "AUTH") {
		t.Fatal("password sent without TLS")
	}
}

func TestNewPicksSender(t *testing.T) {
	if s, ok := New(Config{ResendAPIKey: "k", SMTPUser: "u", SMTPPassword: "ab cd"}).(*SMTP); !ok || s.password != "abcd" {
		t.Fatal("SMTP should win, with the spaces of the app password removed")
	}
	if _, ok := New(Config{ResendAPIKey: "k"}).(*Resend); !ok {
		t.Fatal("want Resend")
	}
	if _, ok := New(Config{}).(Log); !ok {
		t.Fatal("want Log")
	}
}
