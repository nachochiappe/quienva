package pair

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func await(t *testing.T, c *Client, state string) Snapshot {
	t.Helper()
	select {
	case v := <-c.Updates():
		if v.State != state {
			t.Fatalf("want %s, got %+v", state, v)
		}
		return v
	case <-time.After(6 * time.Second):
		t.Fatalf("timeout waiting for %s", state)
	}
	return Snapshot{}
}

func testPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strings.Split(l.Addr().String(), ":")[1]
}

func openTest(t *testing.T, path, service string) *Client {
	t.Helper()
	c, err := openAt(path, service)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		select {
		case <-c.done:
		default:
			c.Close()
		}
	})
	return c
}

func TestLifecycle(t *testing.T) {
	service := testPort(t)
	aPath, bPath := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	a, b := openTest(t, aPath, service), openTest(t, bPath, service)
	await(t, a, "setup")
	await(t, b, "setup")
	a.Send(Command{Action: "create", Name: "Ana"})
	invite := await(t, a, "inviting")
	if len(invite.Code) != 6 || invite.Expires <= time.Now().Unix() {
		t.Fatal(invite)
	}
	join := Command{Action: "join", Name: "José", Code: "000001", Address: "127.0.0.1"}
	if join.Code == invite.Code {
		join.Code = "000002"
	}
	b.Send(join)
	await(t, b, "joining")
	if await(t, b, "setup").Error == "" {
		t.Fatal("expected a rejected code")
	}
	join.Code = invite.Code
	b.Send(join)
	await(t, b, "joining")
	if await(t, a, "online").Peer != "José" || await(t, b, "online").Peer != "Ana" {
		t.Fatal("peer names")
	}

	b.Send(Command{Action: "busy"})
	if v := await(t, a, "online"); v.Theirs != "busy" || v.Notice != "notice.busy" {
		t.Fatal(v)
	}
	if v := await(t, b, "online"); v.Mine != "busy" || v.Notice != "" {
		t.Fatal(v)
	}
	a.Send(Command{Action: "going"})
	if v := await(t, a, "online"); v.Mine != "going" {
		t.Fatal(v)
	}
	if v := await(t, b, "online"); v.Theirs != "going" || v.Notice == "" {
		t.Fatal(v)
	}
	b.Send(Command{Action: "clear"})
	for _, c := range []*Client{a, b} {
		if v := await(t, c, "online"); v.Theirs != "idle" || v.Mine != "idle" || v.Expires != 0 || v.Notice != "" {
			t.Fatal(v)
		}
	}

	a.Send(Command{Action: "going"})
	b.Send(Command{Action: "going"})
	va, vb := await(t, a, "online"), await(t, b, "online")
	if va.Mine != vb.Theirs || vb.Mine != va.Theirs || (va.Mine == "going") == (vb.Mine == "going") {
		t.Fatalf("inconsistent winner %+v %+v", va, vb)
	}
	b.Close()
	await(t, a, "offline")
	a.Close()

	a = openTest(t, aPath, service)
	await(t, a, "offline")
	b = openTest(t, bPath, service)
	await(t, b, "offline")
	for _, c := range []*Client{a, b} {
		if v := await(t, c, "online"); v.Notice != "" || v.Mine != "idle" || v.Theirs != "idle" {
			t.Fatal(v)
		}
	}

	a.Send(Command{Action: "unlink"})
	for _, c := range []*Client{a, b} {
		await(t, c, "setup")
	}
	for _, p := range []string{aPath, bPath} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("pair still stored")
		}
	}
}

func TestExpiryAndChanges(t *testing.T) {
	var r round
	r.reset()
	now := time.Unix(100, 0)
	if !r.apply(now, true, "busy") || !r.apply(now, false, "busy") || !r.apply(now.Add(time.Second), true, "going") {
		t.Fatal(r)
	}
	if r.apply(now, false, "going") || r.Expires != 160 {
		t.Fatal(r)
	}
	if !r.apply(now, true, "busy") || !r.apply(now, false, "going") {
		t.Fatal(r)
	}
	gen := r.Generation
	if r.expire(now.Add(59*time.Second)) || !r.expire(now.Add(time.Minute)) || r.Host != "idle" || r.Guest != "idle" || r.Generation == gen {
		t.Fatal(r)
	}
}

func TestValidation(t *testing.T) {
	c := openTest(t, filepath.Join(t.TempDir(), "pair.json"), testPort(t))
	await(t, c, "setup")
	for _, cmd := range []Command{
		{Action: "create", Name: "  "},
		{Action: "join", Name: "Ana", Code: "12 456"},
		{Action: "join", Name: "Ana", Code: "123456", Address: "example.com"},
	} {
		c.Send(cmd)
		if await(t, c, "setup").Error == "" {
			t.Fatal(cmd)
		}
	}
	c.Send(Command{Action: "create", Name: "Ana"})
	await(t, c, "inviting")
	c.Send(Command{Action: "cancel"})
	v := await(t, c, "setup")
	if v.Code != "" || v.Expires != 0 {
		t.Fatal(v)
	}
	data, _ := json.Marshal(v)
	if !strings.Contains(string(data), `"notice":""`) {
		t.Fatal("missing IPC key")
	}
}

// Opt-in because broadcast discovery needs local network permission and can
// be disabled by a VPN, firewall, or network isolation policy.
func TestLANDiscovery(t *testing.T) {
	if os.Getenv("QUIENVA_TEST_LAN") != "1" {
		t.Skip("requires a LAN that supports UDP broadcast")
	}
	p := testPort(t)
	a := openTest(t, filepath.Join(t.TempDir(), "a"), p)
	b := openTest(t, filepath.Join(t.TempDir(), "b"), p)
	await(t, a, "setup")
	await(t, b, "setup")
	a.Send(Command{Action: "create", Name: "Ana"})
	v := await(t, a, "inviting")
	b.Send(Command{Action: "join", Name: "Sofi", Code: v.Code})
	await(t, b, "joining")
	await(t, b, "online")
	await(t, a, "online")
	b.Send(Command{Action: "unlink"})
	await(t, a, "setup")
	await(t, b, "setup")
}

func TestCorruptFileIsPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pair.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	c := openTest(t, path, testPort(t))
	await(t, c, "setup")
	backups, _ := filepath.Glob(path + ".invalid-*")
	if len(backups) != 1 {
		t.Fatalf("expected backup, got %v", backups)
	}
}

func TestInterruptedInvitation(t *testing.T) {
	service := testPort(t)
	aPath, bPath := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	a, b := openTest(t, aPath, service), openTest(t, bPath, service)
	await(t, a, "setup")
	await(t, b, "setup")
	a.Send(Command{Action: "create", Name: "Ana"})
	v := await(t, a, "inviting")
	// Simulate a failed guest save after its hello has reached the host.
	if err := os.Mkdir(bPath, 0700); err != nil {
		t.Fatal(err)
	}
	b.Send(Command{Action: "join", Name: "José", Code: v.Code, Address: "127.0.0.1"})
	await(t, b, "joining")
	if await(t, b, "setup").Error == "" || await(t, a, "setup").Error == "" {
		t.Fatal("expected a failed pairing")
	}
	if _, err := os.Stat(aPath); !os.IsNotExist(err) {
		t.Fatal("host recorded a unilateral pair")
	}
}

func TestClosingNote(t *testing.T) {
	p := testPort(t)
	aPath, bPath := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	a, b := openTest(t, aPath, p), openTest(t, bPath, p)
	await(t, a, "setup")
	await(t, b, "setup")
	a.Send(Command{Action: "create", Name: "Ana"})
	invite := await(t, a, "inviting")
	b.Send(Command{Action: "join", Name: "José", Code: invite.Code, Address: "127.0.0.1"})
	await(t, b, "joining")
	await(t, a, "online")
	await(t, b, "online")

	for _, tc := range []struct {
		sender, recipient *Client
		text, want        string
	}{
		{a, b, "  Era un paquete 📦  ", "Ana · Era un paquete 📦"},
		{b, a, "Era\nel vecino", "José · Era el vecino"},
		{a, b, "  \t ", ""},
		{b, a, "", ""},
		{a, b, strings.Repeat("á", 120), "Ana · " + strings.Repeat("á", MaxNoteLength)},
	} {
		tc.sender.Send(Command{Action: "going", Note: "draft"})
		if v := await(t, tc.sender, "online"); v.Notice != "" || v.Mine != "going" {
			t.Fatal(v)
		}
		if v := await(t, tc.recipient, "online"); v.Notice != "notice.going" {
			t.Fatal(v)
		}
		tc.sender.Send(Command{Action: "clear", Note: tc.text})
		if v := await(t, tc.sender, "online"); v.Notice != "" || v.Mine != "idle" {
			t.Fatal(v)
		}
		if v := await(t, tc.recipient, "online"); v.Notice != tc.want || v.Theirs != "idle" || v.Expires != 0 {
			t.Fatal(v)
		}
	}
	for _, path := range []string{aPath, bPath} {
		data, err := os.ReadFile(path)
		if err != nil || strings.Contains(string(data), "Era") {
			t.Fatalf("invalid stored data: %v", err)
		}
	}
}
