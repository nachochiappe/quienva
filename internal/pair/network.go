package pair

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"
)

const port = "43827"

type message struct {
	Type       string
	Name       string `json:",omitempty"`
	Code       string `json:",omitempty"`
	Action     string `json:",omitempty"`
	Note       string `json:",omitempty"`
	Generation uint64 `json:",omitempty"`
	Round      *round `json:",omitempty"`
}

type link struct {
	*tls.Conn
	lines *bufio.Scanner
}

func newLink(conn *tls.Conn) *link {
	s := bufio.NewScanner(conn)
	s.Buffer(make([]byte, 2048), 2048)
	return &link{conn, s}
}

func (l *link) read(timeout time.Duration) (message, error) {
	var msg message
	l.SetReadDeadline(time.Now().Add(timeout))
	if !l.lines.Scan() {
		return msg, errors.New("conexión cerrada")
	}
	return msg, json.Unmarshal(l.lines.Bytes(), &msg)
}

func (l *link) write(m message) error {
	l.SetWriteDeadline(time.Now().Add(time.Second))
	return json.NewEncoder(l).Encode(m)
}

type event struct {
	conn   *link
	msg    message
	failed bool
}

func emit(ctx context.Context, ch chan<- event, e event) bool {
	select {
	case <-ctx.Done():
		return false
	case ch <- e:
		return true
	}
}

func (l *link) receive(ctx context.Context, ch chan<- event) {
	for {
		m, err := l.read(7 * time.Second)
		if !emit(ctx, ch, event{conn: l, msg: m, failed: err != nil}) || err != nil {
			return
		}
	}
}

// Discovery is optional. Only the inviter needs a listening socket. A guest
// can always use the IPv4 address in the invitation if UDP is filtered.
const query = "quienva/1 find "
const reply = "quienva/1 here"

func advertise(ctx context.Context, service, tag string) {
	socket, err := net.ListenPacket("udp4", ":"+service)
	if err != nil {
		return
	}
	defer socket.Close()
	stop := context.AfterFunc(ctx, func() { socket.Close() })
	defer stop()
	var buf [128]byte
	for {
		n, addr, err := socket.ReadFrom(buf[:])
		if err != nil {
			return
		}
		if string(buf[:n]) == query+tag {
			socket.WriteTo([]byte(reply), addr)
		}
	}
}

func discover(ctx context.Context, service, tag string) string {
	s, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return ""
	}
	defer s.Close()
	stop := context.AfterFunc(ctx, func() { s.Close() })
	defer stop()
	dst, err := net.ResolveUDPAddr("udp4", "255.255.255.255:"+service)
	if err != nil {
		return ""
	}
	s.SetDeadline(time.Now().Add(900 * time.Millisecond))
	s.WriteToUDP([]byte(query+tag), dst)
	var buf [128]byte
	for {
		n, src, err := s.ReadFromUDP(buf[:])
		if err != nil {
			return ""
		}
		if src.Port == dst.Port && string(buf[:n]) == reply {
			return src.IP.String()
		}
	}
}

func localIP() string {
	ifaces, _ := net.Interfaces()
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || ip.To4() == nil || !ip.IsPrivate() {
				continue
			}
			if strings.HasPrefix(iface.Name, "en") || strings.HasPrefix(iface.Name, "Wi-Fi") {
				return ip.String()
			}
			if fallback == "" {
				fallback = ip.String()
			}
		}
	}
	return fallback
}

func listen(ctx context.Context, ch chan<- event, service string, id identity) error {
	cfg, err := id.tlsConfig()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", ":"+service)
	if err != nil {
		return err
	}
	tag := "new"
	if id.Pin != "" {
		tag = id.ownPin()
	}
	go advertise(ctx, service, tag)
	go func() {
		defer listener.Close()
		stop := context.AfterFunc(ctx, func() { listener.Close() })
		defer stop()
		slots := make(chan struct{}, 4)
		for {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				raw.Close()
				continue
			}
			go func() {
				defer func() { <-slots }()
				l := newLink(tls.Server(raw, cfg))
				m, err := l.read(4 * time.Second)
				if err != nil || m.Type != "hello" || !emit(ctx, ch, event{conn: l, msg: m}) {
					l.Close()
				}
			}()
		}
	}()
	return nil
}

func connect(ctx context.Context, ch chan<- event, service string, id identity, code string) {
	cfg, err := id.tlsConfig()
	if err != nil {
		emit(ctx, ch, event{failed: true})
		return
	}
	tag := id.Pin
	if tag == "" {
		tag = "new"
	}
	for attempt := 0; ctx.Err() == nil; attempt++ {
		ip := id.Address
		if ip == "" || (id.Pin != "" && attempt%2 == 1) {
			ip = discover(ctx, service, tag)
		}
		if ip != "" {
			dialer := tls.Dialer{Config: cfg, NetDialer: &net.Dialer{Timeout: 2 * time.Second}}
			raw, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort(ip, service))
			if err == nil {
				l := newLink(raw.(*tls.Conn))
				if l.write(message{Type: "hello", Code: code, Name: id.Name}) == nil {
					m, err := l.read(4 * time.Second)
					if err == nil {
						if !emit(ctx, ch, event{conn: l, msg: m}) {
							l.Close()
						}
						return
					}
				}
				l.Close()
			}
		}
		if id.Pin == "" && attempt >= 2 {
			emit(ctx, ch, event{failed: true})
			return
		}
		delay := 2 * time.Second
		if id.Pin == "" {
			delay = 300 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
