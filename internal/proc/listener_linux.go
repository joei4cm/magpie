package proc

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// listeningOn reads /proc: the listening sockets on port from
// /proc/net/tcp and tcp6, then the processes holding them, among those
// whose descriptors this user may read. Only the sockets on host (or on
// every interface) are read when host names one: a socket on another
// address holds no port of host's (#7754).
func listeningOn(ctx context.Context, host string, port int) ([]int, error) {
	want := addrHost(host)
	inodes := map[string]bool{}
	read := false
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		read = true
		for k := range listenInodes(string(b), port, want) {
			inodes[k] = true
		}
	}
	if !read {
		return nil, fmt.Errorf("can't read /proc/net/tcp")
	}
	if len(inodes) == 0 {
		return nil, nil
	}
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var ps []int
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		if ctx.Err() != nil {
			return ps, ctx.Err()
		}
		fds, err := os.ReadDir(filepath.Join("/proc", d.Name(), "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			l, err := os.Readlink(filepath.Join("/proc", d.Name(), "fd", fd.Name()))
			if err == nil && strings.HasPrefix(l, "socket:[") && inodes[strings.TrimSuffix(strings.TrimPrefix(l, "socket:["), "]")] {
				ps = append(ps, pid)
				break
			}
		}
	}
	return ps, nil
}

// listenInodes are the inodes of the sockets listening (st 0A) on port in
// a /proc/net/tcp table, and on the address want when it names one.
func listenInodes(table string, port int, want net.IP) map[string]bool {
	out := map[string]bool{}
	wantPort := fmt.Sprintf("%04X", port)
	for _, l := range strings.Split(table, "\n")[1:] {
		f := strings.Fields(l)
		if len(f) < 10 || f[3] != "0A" {
			continue
		}
		addr, p, ok := strings.Cut(f[1], ":")
		if !ok || !strings.EqualFold(p, wantPort) {
			continue
		}
		if !addrMatches(procAddr(addr), want) {
			continue
		}
		if f[9] != "0" {
			out[f[9]] = true
		}
	}
	return out
}

// procAddr is the address a /proc/net/tcp table names in hex: the bytes
// the kernel wrote, each word the little end first.
func procAddr(hex string) net.IP {
	switch len(hex) {
	case 8: // IPv4: one word
		w, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return nil
		}
		return net.IPv4(byte(w), byte(w>>8), byte(w>>16), byte(w>>24)).To4()
	case 32: // IPv6: four words
		b := make([]byte, 16)
		for i := 0; i < 4; i++ {
			w, err := strconv.ParseUint(hex[i*8:i*8+8], 16, 32)
			if err != nil {
				return nil
			}
			b[i*4], b[i*4+1], b[i*4+2], b[i*4+3] = byte(w), byte(w>>8), byte(w>>16), byte(w>>24)
		}
		return net.IP(b)
	}
	return nil
}

func executable(pid int) (string, error) {
	return os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
}

// processName is /proc/<pid>/comm, which any user may read.
func processName(pid int) string {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
