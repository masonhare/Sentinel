package portal

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSMTPEncryptedSubmissionAndSafeFailures(t *testing.T) {
	certServer := httptest.NewTLSServer(http.NotFoundHandler())
	certificate := certServer.TLS.Certificates[0]
	leaf := certServer.Certificate()
	certServer.Close()
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	for _, scenario := range []struct {
		name        string
		code        int
		drop        bool
		unknownRoot bool
		want        string
		authReject  bool
	}{
		{"accepted", 250, false, false, "", false}, {"temporary", 450, false, false, "SMTP recipient rejected (code 450)", false}, {"permanent", 550, false, false, "SMTP recipient rejected (code 550)", false}, {"uncertain", 250, true, false, "SMTP message acceptance connection failed or timed out", false}, {"untrusted", 250, false, true, "SMTP TLS certificate or handshake failed", false}, {"authentication", 250, false, false, "SMTP authentication rejected (code 535)", true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan struct{})
			data := make(chan string, 1)
			go func() {
				defer close(done)
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(3 * time.Second))
				reader := bufio.NewReader(conn)
				fmt.Fprint(conn, "220 localhost test SMTP\r\n")
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO"):
						fmt.Fprint(conn, "250-localhost\r\n250 AUTH PLAIN\r\n")
					case strings.HasPrefix(line, "AUTH"):
						if scenario.authReject {
							fmt.Fprint(conn, "535 Credentials rejected\r\n")
						} else {
							fmt.Fprint(conn, "235 Authentication successful\r\n")
						}
					case strings.HasPrefix(line, "MAIL"):
						fmt.Fprint(conn, "250 Sender accepted\r\n")
					case strings.HasPrefix(line, "RCPT"):
						fmt.Fprintf(conn, "%d Recipient response\r\n", scenario.code)
					case strings.HasPrefix(line, "DATA"):
						fmt.Fprint(conn, "354 End with dot\r\n")
						raw, err := textproto.NewReader(reader).ReadDotBytes()
						if err != nil {
							return
						}
						data <- string(raw)
						if scenario.drop {
							return
						}
						fmt.Fprint(conn, "250 Accepted\r\n")
					case strings.HasPrefix(line, "QUIT"):
						fmt.Fprint(conn, "221 Bye\r\n")
						return
					default:
						fmt.Fprint(conn, "500 Unexpected command\r\n")
					}
				}
			}()
			_, port, _ := net.SplitHostPort(listener.Addr().String())
			number, _ := strconv.Atoi(port)
			cfg := EmailConfig{Host: "127.0.0.1", Port: number, Transport: "tls", Username: "sender@example.test", From: "sender@example.test"}
			trusted := roots
			if scenario.unknownRoot {
				trusted = x509.NewCertPool()
			}
			err = smtpTransmit(context.Background(), cfg, "fake-smtp-secret", []string{"it@example.test"}, []byte("Subject: Test\r\n\r\nHello\r\n"), trusted)
			if scenario.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				select {
				case raw := <-data:
					if !strings.Contains(raw, "Hello") {
						t.Fatal("body missing")
					}
				default:
					t.Fatal("SMTP did not receive message")
				}
			} else if err == nil || err.Error() != scenario.want {
				t.Fatal("wrong safe SMTP outcome", err)
			}
			if strings.Contains(fmt.Sprint(err), "fake-smtp-secret") {
				t.Fatal("credential leaked")
			}
			if failure, ok := err.(*MailFailure); ok && scenario.drop && !failure.Uncertain {
				t.Fatal("ambiguous DATA acceptance retried as safe")
			}
			select {
			case <-done:
			case <-time.After(4 * time.Second):
				t.Fatal("SMTP check did not terminate")
			}
		})
	}
}

func TestSMTPRequiresSTARTTLSBeforeAuthentication(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	commands := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(2 * time.Second))
		fmt.Fprint(conn, "220 localhost\r\n")
		reader := bufio.NewReader(conn)
		var all strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				break
			}
			all.WriteString(line)
			if strings.HasPrefix(line, "EHLO") {
				fmt.Fprint(conn, "250 localhost\r\n")
			} else {
				fmt.Fprint(conn, "500 Unsupported\r\n")
			}
		}
		commands <- all.String()
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	number, _ := strconv.Atoi(port)
	err = SMTPTransmit(context.Background(), EmailConfig{Host: "127.0.0.1", Port: number, Transport: "starttls", Username: "sender@example.test"}, "fake-secret", []string{"it@example.test"}, nil)
	if err == nil || err.Error() != "SMTP server does not offer required STARTTLS" {
		t.Fatal(err)
	}
	if sent := <-commands; strings.Contains(sent, "AUTH") || strings.Contains(sent, "MAIL") {
		t.Fatal("plaintext authentication or message submission occurred")
	}
}
