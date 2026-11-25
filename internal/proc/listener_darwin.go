package proc

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// listeningOn asks lsof, which lists this user's processes. It is asked for
// the address as well (-F pn): a program listening on the same port number
// at another address holds no port of ours, and is not one of ours (#7754).
func listeningOn(ctx context.Context, host string, port int) ([]int, error) {
	lsof := "/usr/sbin/lsof"
	if _, err := os.Stat(lsof); err != nil {
		lsof = "lsof"
	}
	out, err := CommandContext(ctx, lsof, "-nP", "-a", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-F", "pn").Output()
	var ee *exec.ExitError
	if err != nil && !(errors.As(err, &ee) && len(bytes.TrimSpace(out)) == 0) {
		return nil, err
	}
	// lsof says 1 for none found
	return pidsOn(string(out), addrHost(host)), nil
}

// pidsOn reads lsof's field output (-F pn): the id of each process whose
// socket is on the address want holds — the same address, or every
// interface, which holds the port for any address. A socket whose address
// lsof didn't say is a holder: an address that can't be read is unknown,
// never left out. A name no id came with is read as unknown too, and every
// process on the port is then a holder.
func pidsOn(out string, want net.IP) []int {
	var ps, all []int
	seen := map[int]bool{}
	seenAll := map[int]bool{}
	unknown := false
	pid := 0
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "p"):
			pid, _ = strconv.Atoi(strings.TrimPrefix(l, "p"))
			if pid > 0 && !seenAll[pid] {
				seenAll[pid] = true
				all = append(all, pid)
			}
		case strings.HasPrefix(l, "n"):
			if pid == 0 {
				unknown = true
				continue
			}
			if addrMatches(lsofAddr(l[1:]), want) && !seen[pid] {
				seen[pid] = true
				ps = append(ps, pid)
			}
		}
	}
	if unknown {
		return all
	}
	return ps
}

// lsofAddr is the address in lsof's name field of a socket: the host
// before the port, as the system writes it ("127.0.0.1:3425", "*:3425",
// "[::1]:3425"). nil when the name is another shape, which is an address
// that can't be read.
func lsofAddr(name string) net.IP {
	if i := strings.IndexByte(name, ' '); i >= 0 {
		name = name[:i]
	}
	h, _, err := net.SplitHostPort(name)
	if err != nil {
		return nil
	}
	return addrHost(h)
}

// executable reads kern.procargs2: the argument count, then the path the
// process was started from.
func executable(pid int) (string, error) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return "", err
	}
	if len(b) < 5 {
		return "", errors.New("no program path")
	}
	b = b[4:]
	if i := bytes.IndexByte(b, 0); i > 0 {
		return string(b[:i]), nil
	}
	return "", errors.New("no program path")
}

// processName is the program's name by ps, which names any user's process
// where the path (kern.procargs2) is denied.
func processName(pid int) string {
	out, err := CommandContext(context.Background(), "ps", "-o", "comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
