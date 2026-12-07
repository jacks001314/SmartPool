package notifications

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Host       string
	Port       int
	Username   string
	Password   string
	From       string
	TLSMode    string
	ConsoleURL string
	Timeout    time.Duration
}

type SMTPSender struct {
	config Config
}

func NewSMTP(config Config) (*SMTPSender, error) {
	config.Host = strings.TrimSpace(config.Host)
	config.Username = strings.TrimSpace(config.Username)
	config.From = strings.TrimSpace(config.From)
	config.TLSMode = strings.ToLower(strings.TrimSpace(config.TLSMode))
	config.ConsoleURL = strings.TrimRight(strings.TrimSpace(config.ConsoleURL), "/")
	if config.Host == "" {
		return nil, errors.New("SMTP host is required")
	}
	if config.Port < 1 || config.Port > 65535 {
		return nil, errors.New("SMTP port is invalid")
	}
	if config.Timeout <= 0 {
		config.Timeout = 15 * time.Second
	}
	parsed, err := mail.ParseAddress(config.From)
	if err != nil || parsed.Address == "" {
		return nil, errors.New("SMTP from address is invalid")
	}
	config.From = parsed.Address
	if config.TLSMode == "" {
		config.TLSMode = "starttls"
	}
	if config.TLSMode != "starttls" && config.TLSMode != "tls" && config.TLSMode != "none" {
		return nil, errors.New("SMTP TLS mode must be starttls, tls or none")
	}
	if (config.Username == "") != (config.Password == "") {
		return nil, errors.New("SMTP username and password must be provided together")
	}
	if config.ConsoleURL == "" {
		return nil, errors.New("console URL is required")
	}
	return &SMTPSender{config: config}, nil
}

func (s *SMTPSender) SendVerification(ctx context.Context, to, token string) error {
	link := s.config.ConsoleURL + "/verify-email?token=" + token
	return s.send(ctx, to, "验证你的 Syntropy Model Gateway 邮箱", "你好：\n\n请在浏览器中打开以下链接完成邮箱验证，链接将在 24 小时后过期：\n\n"+link+"\n\n如果不是你创建了账号，请忽略这封邮件。\n")
}

func (s *SMTPSender) SendPasswordReset(ctx context.Context, to, token string) error {
	link := s.config.ConsoleURL + "/reset-password?token=" + token
	return s.send(ctx, to, "重设你的 Syntropy Model Gateway 密码", "你好：\n\n请在浏览器中打开以下链接设置新密码，链接将在 30 分钟后过期：\n\n"+link+"\n\n如果不是你发起的操作，请忽略这封邮件。\n")
}

func (s *SMTPSender) send(ctx context.Context, to, subject, body string) error {
	recipient, err := mail.ParseAddress(strings.TrimSpace(to))
	if err != nil || recipient.Address == "" {
		return errors.New("recipient address is invalid")
	}
	dialer := &net.Dialer{Timeout: s.config.Timeout}
	address := net.JoinHostPort(s.config.Host, strconv.Itoa(s.config.Port))
	var conn net.Conn
	if s.config.TLSMode == "tls" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: s.config.Host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(s.config.Timeout)
	_ = conn.SetDeadline(deadline)

	client, err := smtp.NewClient(conn, s.config.Host)
	if err != nil {
		return fmt.Errorf("create SMTP client: %w", err)
	}
	defer client.Close()
	if s.config.TLSMode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP server does not advertise STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{ServerName: s.config.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("start SMTP TLS: %w", err)
		}
	}
	if s.config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.Host)); err != nil {
			return fmt.Errorf("authenticate SMTP client: %w", err)
		}
	}
	if err := client.Mail(s.config.From); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(recipient.Address); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("start SMTP message: %w", err)
	}
	message := buildMessage(s.config.From, recipient.Address, subject, body)
	if _, err := io.WriteString(writer, message); err != nil {
		_ = writer.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish SMTP message: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("close SMTP session: %w", err)
	}
	return nil
}

func buildMessage(from, to, subject, body string) string {
	encoder := base64.StdEncoding
	bodyEncoded := encoder.EncodeToString([]byte(body))
	writer := &strings.Builder{}
	writeHeader(writer, "From", from)
	writeHeader(writer, "To", to)
	writeHeader(writer, "Subject", mime.QEncoding.Encode("utf-8", subject))
	writeHeader(writer, "Date", time.Now().Format(time.RFC1123Z))
	writeHeader(writer, "MIME-Version", "1.0")
	writeHeader(writer, "Content-Type", `text/plain; charset="utf-8"`)
	writeHeader(writer, "Content-Transfer-Encoding", "base64")
	writer.WriteString("\r\n")
	scanner := bufio.NewScanner(strings.NewReader(bodyEncoded))
	for scanner.Scan() {
		writer.WriteString(scanner.Text())
		writer.WriteString("\r\n")
	}
	return writer.String()
}

func writeHeader(writer *strings.Builder, name, value string) {
	clean := strings.NewReplacer("\r", "", "\n", "").Replace(value)
	writer.WriteString(name)
	writer.WriteString(": ")
	writer.WriteString(clean)
	writer.WriteString("\r\n")
}
