//go:build linux

package proc

import (
	"net"
	"testing"
)

// A /proc/net/tcp table's rows are read with their address: a socket on
// another address holds no port of ours (#7754). A socket on every
// interface holds it for any address, and is ours.
func TestListenInodesReadsTheAddress(t *testing.T) {
	table := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1F91 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 11111 1 0000 100 0 0 10 0
   1: 0200007F:1F91 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 22222 1 0000 100 0 0 10 0
   2: 00000000:1F91 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 33333 1 0000 100 0 0 10 0
   3: 0100007F:1F92 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 44444 1 0000 100 0 0 10 0
   4: 0100007F:1F91 00000000:0000 01 00000000:00000000 00:00000000 00000000     0        0 55555 1 0000 100 0 0 10 0
`
	for _, c := range []struct {
		name   string
		addr   net.IP
		port   int
		inodes []string
	}{
		{"our address", net.ParseIP("127.0.0.1"), 8081, []string{"11111", "33333"}},
		{"another address", net.ParseIP("127.0.0.2"), 8081, []string{"22222", "33333"}},
		{"every interface", net.ParseIP("0.0.0.0"), 8081, []string{"11111", "22222", "33333"}},
		{"any address", nil, 8081, []string{"11111", "22222", "33333"}},
		{"another port", net.ParseIP("127.0.0.1"), 8082, []string{"44444"}},
	} {
		got := listenInodes(table, c.port, c.addr)
		if len(got) != len(c.inodes) {
			t.Errorf("%s: %v, want %v", c.name, got, c.inodes)
			continue
		}
		for _, in := range c.inodes {
			if !got[in] {
				t.Errorf("%s: %v lacks %s", c.name, got, in)
			}
		}
	}
}

// The address a /proc/net/tcp table names in hex is the one the socket is
// on: the kernel writes each word the little end first.
func TestProcAddr(t *testing.T) {
	for hex, want := range map[string]string{
		"0100007F": "127.0.0.1",
		"0200007F": "127.0.0.2",
		"00000000": "0.0.0.0",
		"0100000A": "10.0.0.1",
	} {
		if got := procAddr(hex); got == nil || got.String() != want {
			t.Errorf("procAddr(%q) = %v, want %s", hex, got, want)
		}
	}
	if got := procAddr("nonsense"); got != nil {
		t.Errorf("procAddr of an address that isn't one: %v", got)
	}
	if got := procAddr("0100007F00"); got != nil {
		t.Errorf("procAddr of an address of another length: %v", got)
	}
}
