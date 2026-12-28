package pair

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Client struct {
	commands chan Command
	updates  chan Snapshot
	stop     chan struct{}
	done     chan struct{}
}

func Open() (*Client, error) {
	dir := os.Getenv("QUIENVA_HOME")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, "QuienVa")
	}
	return openAt(filepath.Join(dir, "pair.json"), port)
}

func openAt(path, service string) (*Client, error) {
	id, err := load(path)
	if err != nil {
		return nil, err
	}
	c := &Client{make(chan Command, 8), make(chan Snapshot, 16), make(chan struct{}), make(chan struct{})}
	s := &session{Client: c, path: path, service: service, id: id}
	go s.run()
	return c, nil
}

func (c *Client) Send(cmd Command) {
	select {
	case c.commands <- cmd:
	case <-c.done:
	}
}

func (c *Client) Updates() <-chan Snapshot { return c.updates }
func (c *Client) Close()                   { close(c.stop); <-c.done }

// A single goroutine owns the connection, persistence and all UI state.
type session struct {
	*Client
	path, service string
	id            identity
	code          string
	inviteUntil   time.Time
	misses        int
	round         round
	conn          *link
	events        chan event
	cancel        context.CancelFunc
	lastPing      time.Time
}

func (s *session) run() {
	defer close(s.done)
	defer close(s.updates)
	defer s.disconnect()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	s.round.reset()
	s.start()
	for {
		select {
		case <-s.stop:
			return
		case cmd := <-s.commands:
			s.command(cmd)
		case ev := <-s.events:
			s.handle(ev)
		case <-ticker.C:
			s.tick(time.Now())
		}
	}
}

func (s *session) publish(problem, note string) {
	v := Snapshot{State: "setup", Name: s.id.Name, Peer: s.id.Peer, Mine: "idle", Theirs: "idle", Error: problem, Notice: note}
	switch {
	case s.conn != nil:
		v.State = "online"
		v.Mine, v.Theirs = s.round.Host, s.round.Guest
		if !s.id.Host {
			v.Mine, v.Theirs = v.Theirs, v.Mine
		}
		v.Expires = s.round.Expires
	case s.id.Pin != "":
		v.State = "offline"
	case s.code != "" && s.id.Host:
		v.State = "inviting"
		v.Code, v.Address, v.Expires = s.code, localIP(), s.inviteUntil.Unix()
	case s.code != "":
		v.State = "joining"
	}
	select {
	case s.updates <- v:
	case <-s.stop:
	}
}

func (s *session) disconnect() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.events = nil
	if s.conn != nil {
		s.conn.Close()
		s.conn = nil
	}
	s.round.reset()
}

func (s *session) background() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.events = make(chan event)
	return ctx
}

func (s *session) start() {
	s.disconnect()
	if s.id.Pin != "" || s.code != "" {
		ctx := s.background()
		if s.id.Host {
			if err := listen(ctx, s.events, s.service, s.id); err != nil {
				s.disconnect()
				if s.id.Pin == "" {
					s.reset("error.port")
					return
				}
				s.publish("", "")
				return
			}
		} else {
			go connect(ctx, s.events, s.service, s.id, s.code)
		}
	}
	s.publish("", "")
}

func (s *session) reset(problem string) {
	s.disconnect()
	s.id = identity{Name: s.id.Name}
	s.code = ""
	s.misses = 0
	s.publish(problem, "")
}

func validName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= 24 && strings.IndexFunc(name, unicode.IsControl) == -1
}

func (s *session) unlink(local bool) {
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.publish("error.unlink", "")
		return
	}
	if local && s.conn != nil {
		s.conn.write(message{Type: "unlink"})
	}
	s.reset("")
}

func (s *session) command(cmd Command) {
	switch cmd.Action {
	case "unlink":
		if s.id.Pin != "" {
			s.unlink(true)
		}
	case "cancel":
		if s.id.Pin == "" {
			s.reset("")
		}
	case "create", "join":
		if s.code != "" || s.id.Pin != "" {
			return
		}
		name := strings.TrimSpace(cmd.Name)
		if !validName(name) {
			s.publish("error.name", "")
			return
		}
		id, err := newIdentity(name, cmd.Action == "create")
		if err != nil {
			s.publish("error.connect", "")
			return
		}
		if id.Host {
			n, err := rand.Int(rand.Reader, big.NewInt(1000000))
			if err != nil {
				s.publish("error.create", "")
				return
			}
			s.code = fmt.Sprintf("%06d", n)
			s.inviteUntil = time.Now().Add(5 * time.Minute)
		} else {
			code := strings.TrimSpace(cmd.Code)
			if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
				s.publish("error.code", "")
				return
			}
			id.Address = strings.TrimSpace(cmd.Address)
			if ip := net.ParseIP(id.Address); id.Address != "" && (ip.To4() == nil || !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())) {
				s.publish("error.ip", "")
				return
			}
			s.code = code
		}
		s.id = id
		s.start()
	case "busy", "going", "clear":
		if s.conn == nil {
			return
		}
		if s.id.Host {
			s.change(cmd.Action, closingNote(cmd.Action, cmd.Note), true, s.round.Generation)
		} else {
			s.send(message{Type: "action", Action: cmd.Action, Note: closingNote(cmd.Action, cmd.Note), Generation: s.round.Generation})
		}
	}
}

func (s *session) send(m message) {
	if s.conn.write(m) != nil {
		s.start()
	}
}

func (s *session) tick(now time.Time) {
	if s.conn == nil {
		if s.id.Host && s.code != "" && !now.Before(s.inviteUntil) {
			s.reset("error.expired")
		}
		if s.id.Pin != "" && s.events == nil {
			s.start()
		}
		return
	}
	if s.id.Host && s.round.expire(now) {
		s.send(message{Type: "state", Round: &s.round})
		s.publish("", "")
	}
	if s.conn != nil && now.Sub(s.lastPing) >= 2*time.Second {
		s.lastPing = now
		s.send(message{Type: "ping"})
	}
}

func (s *session) handle(ev event) {
	if s.conn == nil {
		if ev.failed {
			s.reset("error.notFound")
			return
		}
		s.authenticate(ev.conn, ev.msg)
		return
	}
	if ev.failed {
		s.start()
		return
	}
	m := ev.msg
	switch {
	case m.Type == "unlink":
		s.unlink(false)
	case s.id.Host && m.Type == "action":
		s.change(m.Action, closingNote(m.Action, m.Note), false, m.Generation)
	case !s.id.Host && m.Type == "state" && m.Round != nil:
		s.round = *m.Round
		s.publish("", notice(s.id.Peer, m.Action, closingNote(m.Action, m.Note)))
	}
}

func (s *session) authenticate(l *link, m message) {
	if s.id.Host {
		if s.id.Pin == "" && (!time.Now().Before(s.inviteUntil) || m.Code != s.code) {
			l.write(message{Type: "reject"})
			l.Close()
			s.misses++
			if s.misses >= 5 {
				s.reset("error.attempts")
			}
			return
		}
	} else if (s.id.Pin == "" && m.Type != "offer") || (s.id.Pin != "" && m.Type != "welcome") {
		l.Close()
		if s.id.Pin == "" {
			s.reset("error.wrongCode")
		} else {
			s.start()
		}
		return
	}
	if !validName(m.Name) {
		l.Close()
		if !s.id.Host {
			s.start()
		}
		return
	}
	id := s.id
	id.Pin, id.Peer = remotePin(l.ConnectionState()), m.Name
	id.Address = l.RemoteAddr().(*net.TCPAddr).IP.String()
	if s.id.Pin == "" {
		if err := s.pairFirstTime(l, id, &m); err != nil {
			l.Close()
			s.reset(err.Error())
			return
		}
	} else if id.Address != s.id.Address || id.Peer != s.id.Peer {
		// A stale address is harmless. Discovery retries after a failed dial.
		_ = id.save(s.path)
	}
	s.disconnect()
	s.id = id
	s.code = ""
	s.conn = l
	s.lastPing = time.Now()
	if id.Host {
		if l.write(message{Type: "welcome", Name: id.Name, Round: &s.round}) != nil {
			s.start()
			return
		}
	} else if m.Round != nil {
		s.round = *m.Round
	}
	ctx := s.background()
	go l.receive(ctx, s.events)
	s.publish("", "")
}

func (s *session) change(action, text string, local bool, generation uint64) {
	now := time.Now()
	expired := s.round.expire(now)
	if !expired && (generation != s.round.Generation || !s.round.apply(now, local, action)) {
		return
	}
	m := message{Type: "state", Round: &s.round}
	var note string
	if !expired {
		if local {
			m.Action = action
			m.Note = text
		} else {
			note = notice(s.id.Peer, action, text)
		}
	}
	if s.conn.write(m) != nil {
		s.start()
		return
	}
	s.publish("", note)
}

// Only a valid code reaches this step. Wait for the guest to save the
// invitation before replacing the host's setup screen with a paired state.
func (s *session) pairFirstTime(l *link, id identity, m *message) error {
	interrupted := errors.New("error.interrupted")
	if id.Host {
		if l.write(message{Type: "offer", Name: id.Name}) != nil {
			return interrupted
		}
		ready, err := l.read(4 * time.Second)
		if err != nil || ready.Type != "ready" {
			return interrupted
		}
	}
	if err := id.save(s.path); err != nil {
		return errors.New("error.save")
	}
	if !id.Host {
		if l.write(message{Type: "ready"}) == nil {
			welcome, err := l.read(4 * time.Second)
			if err == nil && welcome.Type == "welcome" && welcome.Round != nil {
				*m = welcome
				return nil
			}
		}
		os.Remove(s.path)
		return interrupted
	}
	return nil
}
