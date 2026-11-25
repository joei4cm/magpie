//go:build windows

package proc

import (
	"net"
	"slices"
	"testing"
)

// Get-NetTCPConnection's answer is read with the address: a program
// listening on the same port number at another address holds no port of
// ours, and is not the holder of it (#7754).
func TestPidsFromNetTCP(t *testing.T) {
	for _, c := range []struct {
		name string
		out  string
		want net.IP
		pids []int
	}{
		{"our address", "127.0.0.1|3425\n", net.ParseIP("127.0.0.1"), []int{3425}},
		{"another address", "192.168.1.5|3425\n", net.ParseIP("127.0.0.1"), nil},
		{"every interface", "0.0.0.0|3425\n", net.ParseIP("127.0.0.1"), []int{3425}},
		{"every interface, ipv6", "::|3425\n", net.ParseIP("127.0.0.1"), []int{3425}},
		{"ipv6", "::1|3425\n", net.ParseIP("::1"), []int{3425}},
		{"two listeners", "127.0.0.1|3425\n192.168.1.5|3426\n", net.ParseIP("127.0.0.1"), []int{3425}},
		{"one process, two sockets", "127.0.0.1|3425\n192.168.1.5|3425\n", net.ParseIP("127.0.0.1"), []int{3425}},
		{"nothing", "", net.ParseIP("127.0.0.1"), nil},
	} {
		got := pidsFromNetTCP(c.out, c.want)
		slices.Sort(got)
		if !slices.Equal(got, c.pids) {
			t.Errorf("%s: %v, want %v", c.name, got, c.pids)
		}
	}
}
