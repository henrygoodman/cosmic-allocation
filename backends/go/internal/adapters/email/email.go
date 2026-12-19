// Package email sends notifications over SMTP.
package email

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"time"
)

const (
	from    = "allocations@example.com"
	timeout = 5 * time.Second
)

// Notifications sends plain, unauthenticated SMTP: enough for a local relay such as Mailpit.
type Notifications struct {
	Addr string // host:port
}

func (n Notifications) Send(ctx context.Context, destination, message string) error {
	if err := n.send(ctx, destination, message); err != nil {
		return fmt.Errorf("email to %s: %w", destination, err)
	}
	return nil
}

// smtp.SendMail would do all this in one call, but without a timeout.
func (n Notifications) send(ctx context.Context, destination, message string) error {
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", n.Addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(n.Addr)
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(destination); err != nil {
		return err
	}
	body, err := client.Data()
	if err != nil {
		return err
	}
	// The message goes in the body only: it can contain user input, which must not reach the headers.
	if _, err := fmt.Fprintf(body, "From: %s\r\nTo: %s\r\nSubject: Allocation service notification\r\n"+
		"Content-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", from, destination, message); err != nil {
		return err
	}
	if err := body.Close(); err != nil {
		return err
	}
	return client.Quit()
}
