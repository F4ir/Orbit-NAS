package main

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Messages to the admin: Discord, Telegram, mail or an own web address.

type Channel struct {
	ID   string            `json:"id"`
	Kind string            `json:"kind"` // discord, telegram, mail, webhook
	On   bool              `json:"on"`
	Conf map[string]string `json:"conf"`
}

type NotifySettings struct {
	Channels []Channel `json:"channels,omitempty"`
	Off      []string  `json:"off,omitempty"` // kinds of messages that are not sent
}

var notifyKinds = []string{"storage", "disks", "shares", "backup", "ups", "login", "updates"}

// the fields of each kind; secret ones never go back to the browser
var channelFields = map[string][]string{
	"discord":  {"url"},
	"telegram": {"token", "chat"},
	"mail":     {"host", "port", "security", "user", "password", "from", "to"},
	"webhook":  {"url"},
}
var channelSecret = map[string]bool{"token": true, "password": true, "discord.url": true}

func isSecret(kind, f string) bool { return channelSecret[f] || channelSecret[kind+"."+f] }

const secretSet = "********" // shown instead of a secret that is filled in

// notify sends a message to all channels, in the background.
func notify(kind, level, text string) {
	n := readState().Notify
	for _, k := range n.Off {
		if k == kind {
			return
		}
	}
	for _, c := range n.Channels {
		if !c.On {
			continue
		}
		go func(c Channel) {
			var err error
			for i := 0; i < 3; i++ { // the internet can be away for a moment
				if err = sendTo(c, level, text); err == nil {
					return
				}
				time.Sleep(time.Duration(20*(i+1)) * time.Second)
			}
			log.Printf("message by %s not sent: %v", c.Kind, err)
		}(c)
	}
}

var notifyClient = &http.Client{Timeout: 20 * time.Second}

func postJSON(u string, v any) error {
	b, _ := json.Marshal(v)
	req, err := http.NewRequest("POST", u, bytes.NewReader(b))
	if err != nil {
		return errors.New("this address is not right")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Orbit-NAS/"+Version)
	resp, err := notifyClient.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) { // the address holds the secret: leave it out
			return ue.Err
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		m, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("the other side answered %d: %s", resp.StatusCode, strings.TrimSpace(string(m)))
	}
	return nil
}

func sendTo(c Channel, level, text string) error {
	name := hostname()
	switch c.Kind {
	case "discord":
		color := map[string]int{"bad": 0xf87171, "warn": 0xfbbf24, "good": 0x34d399}[level]
		if color == 0 {
			color = 0x8b5cf6
		}
		return postJSON(c.Conf["url"], map[string]any{
			"username":         "Orbit",
			"allowed_mentions": map[string]any{"parse": []string{}},
			"embeds":           []map[string]any{{"title": name, "description": text, "color": color, "timestamp": time.Now().UTC().Format(time.RFC3339)}},
		})
	case "telegram":
		mark := map[string]string{"bad": "🔴 ", "warn": "🟠 ", "good": "🟢 "}[level]
		return postJSON("https://api.telegram.org/bot"+c.Conf["token"]+"/sendMessage", map[string]any{"chat_id": c.Conf["chat"], "text": mark + name + "\n" + text})
	case "webhook":
		return postJSON(c.Conf["url"], map[string]any{"title": name, "message": text, "level": level, "time": time.Now().Unix()})
	case "mail":
		return sendMail(c.Conf, name, text)
	}
	return errors.New("unknown kind")
}

// sendMail sends a plain mail through the mail server of the user.
func sendMail(c map[string]string, subject, text string) error {
	host, port := c["host"], c["port"]
	from, err := mail.ParseAddress(c["from"])
	if err != nil {
		return errors.New("the sender is not a mail address")
	}
	to, err := mail.ParseAddressList(c["to"])
	if err != nil {
		return errors.New("the receiver is not a mail address")
	}
	conf := &tls.Config{ServerName: host}
	d := &net.Dialer{Timeout: 20 * time.Second}
	var conn net.Conn
	if c["security"] == "tls" {
		conn, err = tls.DialWithDialer(d, "tcp", net.JoinHostPort(host, port), conf)
	} else {
		conn, err = d.Dial("tcp", net.JoinHostPort(host, port))
	}
	if err != nil {
		return fmt.Errorf("the mail server cannot be reached: %v", err)
	}
	conn.SetDeadline(time.Now().Add(time.Minute))
	cl, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("the mail server does not answer well: %v", err)
	}
	defer cl.Close()
	if c["security"] == "starttls" {
		if err := cl.StartTLS(conf); err != nil {
			return fmt.Errorf("no secure connection with the mail server: %v", err)
		}
	}
	if c["user"] != "" {
		if err := cl.Auth(smtp.PlainAuth("", c["user"], c["password"], host)); err != nil {
			return fmt.Errorf("the mail server refuses the name or password: %v", err)
		}
	}
	if err := cl.Mail(from.Address); err != nil {
		return err
	}
	var names []string
	for _, a := range to {
		if err := cl.Rcpt(a.Address); err != nil {
			return err
		}
		names = append(names, a.String())
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@orbit>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n",
		(&mail.Address{Name: "Orbit", Address: from.Address}).String(), strings.Join(names, ", "), mime.QEncoding.Encode("utf-8", "Orbit "+subject),
		time.Now().Format(time.RFC1123Z), randHex(12), wrap76(base64.StdEncoding.EncodeToString([]byte(text+"\n"))))
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	return b.String() + s
}

var reTgToken = regexp.MustCompile(`^\d{5,}:[A-Za-z0-9_-]{20,}$`)

// checkChannel makes sure the fields are filled in well. Old secrets stay when they are not typed again.
func checkChannel(c *Channel, old *Channel) error {
	fields, known := channelFields[c.Kind]
	if !known {
		return errors.New("unknown kind")
	}
	clean := map[string]string{}
	for _, f := range fields {
		v := strings.TrimSpace(c.Conf[f])
		if strings.ContainsAny(v, "\r\n") {
			return errors.New("this text cannot be used")
		}
		if isSecret(c.Kind, f) && v == secretSet && old != nil {
			v = old.Conf[f]
		}
		clean[f] = v
	}
	c.Conf = clean
	web := func(u string) bool {
		p, err := url.Parse(u)
		return err == nil && (p.Scheme == "https" || p.Scheme == "http") && p.Host != ""
	}
	switch c.Kind {
	case "discord":
		if !strings.HasPrefix(clean["url"], "https://") || !strings.Contains(clean["url"], "/api/webhooks/") {
			return errors.New("paste the webhook address of Discord, it starts with https://discord.com/api/webhooks/")
		}
	case "webhook":
		if !web(clean["url"]) {
			return errors.New("this address is not right")
		}
	case "telegram":
		if !reTgToken.MatchString(clean["token"]) {
			return errors.New("the token of the bot looks like 123456789:ABC...")
		}
		if clean["chat"] == "" {
			return errors.New("fill in the chat number")
		}
	case "mail":
		if clean["security"] != "tls" && clean["security"] != "starttls" && clean["security"] != "none" {
			return errors.New("choose how the connection is secured")
		}
		if clean["port"] == "" {
			clean["port"] = map[string]string{"tls": "465", "starttls": "587", "none": "25"}[clean["security"]]
		}
		if !reDigits.MatchString(clean["port"]) || clean["host"] == "" {
			return errors.New("fill in the mail server and its port")
		}
		if _, err := mail.ParseAddress(clean["from"]); err != nil {
			return errors.New("the sender is not a mail address")
		}
		if _, err := mail.ParseAddressList(clean["to"]); err != nil {
			return errors.New("the receiver is not a mail address")
		}
	}
	return nil
}

func findChannel(id string) *Channel {
	for _, c := range readState().Notify.Channels {
		if c.ID == id {
			c := c
			return &c
		}
	}
	return nil
}

func apiNotify(w http.ResponseWriter, r *http.Request) {
	n := readState().Notify
	out := []Channel{}
	for _, c := range n.Channels {
		show := map[string]string{}
		for f, v := range c.Conf {
			if v != "" && isSecret(c.Kind, f) {
				v = secretSet
			}
			show[f] = v
		}
		c.Conf = show
		out = append(out, c)
	}
	off := n.Off
	if off == nil {
		off = []string{}
	}
	ok(w, map[string]any{"channels": out, "off": off, "kinds": notifyKinds})
}

func apiNotifySave(w http.ResponseWriter, r *http.Request) {
	var c Channel
	if !decode(w, r, &c) {
		return
	}
	old := findChannel(c.ID)
	if c.ID != "" && old == nil {
		fail(w, 400, "not found")
		return
	}
	if err := checkChannel(&c, old); err != nil {
		fail(w, 400, err.Error())
		return
	}
	withState(func(s *State) error {
		if old == nil {
			c.ID = randHex(6)
			s.Notify.Channels = append(s.Notify.Channels, c)
			return nil
		}
		for i := range s.Notify.Channels {
			if s.Notify.Channels[i].ID == c.ID {
				s.Notify.Channels[i] = c
			}
		}
		return nil
	})
	ok(w, map[string]string{"id": c.ID})
}

func apiNotifyDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID string }
	if !decode(w, r, &req) {
		return
	}
	withState(func(s *State) error {
		var keep []Channel
		for _, c := range s.Notify.Channels {
			if c.ID != req.ID {
				keep = append(keep, c)
			}
		}
		s.Notify.Channels = keep
		return nil
	})
	ok(w, nil)
}

func apiNotifyKinds(w http.ResponseWriter, r *http.Request) {
	var req struct{ Off []string }
	if !decode(w, r, &req) {
		return
	}
	off := []string{}
	for _, k := range notifyKinds {
		for _, o := range req.Off {
			if o == k {
				off = append(off, k)
			}
		}
	}
	withState(func(s *State) error { s.Notify.Off = off; return nil })
	ok(w, nil)
}

// apiNotifyTest sends a test and waits for the answer, so a mistake is seen right away.
func apiNotifyTest(w http.ResponseWriter, r *http.Request) {
	var c Channel
	if !decode(w, r, &c) {
		return
	}
	old := findChannel(c.ID)
	if c.Kind == "" && old != nil {
		c = *old
	}
	if err := checkChannel(&c, old); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := sendTo(c, "info", msg("test")); err != nil {
		fail(w, 400, "The test did not arrive: "+err.Error())
		return
	}
	ok(w, nil)
}
