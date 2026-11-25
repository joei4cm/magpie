//go:build !windows

package gui

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/gateway"
)

// yetone (#7754): the take-over read the port's holder on every address, so
// a program listening on the same port number at another address — an
// Android emulator's qemu on the owner's Mac — was named as the holder of
// the gateway's port. The page said "not magpie" and left the older magpie
// running, and the take-over never happened. The holder is read at the
// gateway's own address: a program at another address holds no port of
// ours.
func TestGatewayTakeOverSkipsAnotherAddress(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	port := freePort(t)
	addr := "127.0.0.1:" + strconv.Itoa(port)
	t.Setenv("MAGPIE_ADDR", addr)
	was := gateway.Version
	gateway.Version = "0.1.630"
	defer func() { gateway.Version = was }()
	served.Store(nil)
	oldQuit, oldKill, oldStart := quitWait, killWait, startWait
	quitWait, killWait, startWait = 3*time.Second, 2*time.Second, 5*time.Second
	defer func() { quitWait, killWait, startWait = oldQuit, oldKill, oldStart }()
	t.Cleanup(func() {
		gatewayMu.Lock()
		defer gatewayMu.Unlock()
		if served.Load() != nil && servedRun.stop != nil {
			servedRun.stop()
			<-servedRun.done
		}
		served.Store(nil)
	})

	// a program of another name on the same port number at another address:
	// it holds no port of ours
	if startListener(t, "127.0.0.2:"+strconv.Itoa(port)) == 0 &&
		startListener(t, "[::1]:"+strconv.Itoa(port)) == 0 {
		t.Skip("no second loopback address to listen on here")
	}

	// the older magpie, serving the gateway at our address
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "magpie.real")
	if err := os.WriteFile(bin, b, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-test.run=^$")
	cmd.Env = append(os.Environ(), "MAGPIE_TEST_FAKE_GATEWAY="+addr)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { cmd.Wait(); close(ended) }()
	t.Cleanup(func() { cmd.Process.Kill(); <-ended })
	for deadline := time.Now().Add(10 * time.Second); gateway.ServedBy().Version != "0.1.550"; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the older magpie didn't answer")
		}
	}

	if out := takeOverGateway(); !out.OK {
		t.Fatalf("take-over with a listener at another address: %+v", out)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the older magpie is still running")
	}
}

// startListener starts a child of the test listening on addr, and gives its
// pid: 0 when it couldn't listen there.
func startListener(t *testing.T, addr string) int {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "other-listener")
	if err := os.WriteFile(bin, b, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-test.run=^$")
	cmd.Env = append(os.Environ(), "MAGPIE_TEST_FAKE_LISTEN="+addr)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close(); cmd.Process.Kill(); cmd.Wait() })
	line, _ := bufio.NewReader(out).ReadString('\n')
	if line != "listening\n" {
		return 0
	}
	return cmd.Process.Pid
}
