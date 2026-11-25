//go:build darwin

package proc

import (
	"net"
	"slices"
	"testing"
)

// lsof's field output (-F pn) is read with the address: a program listening
// on the same port number at another address holds no port of ours, and is
// not the holder of it (#7754 — an Android emulator's qemu beside magpie's
// gateway was named as the holder of the gateway's port).
func TestPidsOn(t *testing.T) {
	for _, c := range []struct {
		name string
		out  string
		want net.IP
		pids []int
	}{
		{"our address", "p123\nn127.0.0.1:3425\n", net.ParseIP("127.0.0.1"), []int{123}},
		{"another address", "p123\nn192.168.1.5:3425\n", net.ParseIP("127.0.0.1"), nil},
		{"every interface", "p123\nn*:3425\n", net.ParseIP("127.0.0.1"), []int{123}},
		{"every interface, ipv6", "p123\nn[::]:3425\n", net.ParseIP("127.0.0.1"), []int{123}},
		{"ipv6", "p123\nn[::1]:3425\n", net.ParseIP("::1"), []int{123}},
		{"ipv6, wanted as ipv4", "p123\nn[::1]:3425\n", net.ParseIP("127.0.0.1"), nil},
		{"two processes", "p123\nn127.0.0.1:3425\np456\nn192.168.1.5:3425\n", net.ParseIP("127.0.0.1"), []int{123}},
		{"one process, two sockets", "p123\nn127.0.0.1:3425\nn192.168.1.5:3425\n", net.ParseIP("127.0.0.1"), []int{123}},
		{"an address that can't be read", "p123\nnsomething else\n", net.ParseIP("127.0.0.1"), []int{123}},
		{"a name with no id", "n127.0.0.1:3425\np456\n", net.ParseIP("192.168.1.5"), []int{456}},
		{"nothing", "", net.ParseIP("127.0.0.1"), nil},
	} {
		got := pidsOn(c.out, c.want)
		slices.Sort(got)
		if !slices.Equal(got, c.pids) {
			t.Errorf("%s: %v, want %v", c.name, got, c.pids)
		}
	}
}
