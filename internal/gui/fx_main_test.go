package gui

import (
	"fmt"
	"io"
	"net"
	"os"
	"testing"

	"github.com/yetone/magpie/internal/fx"
	"github.com/yetone/magpie/internal/testenv"
)

// TestMain keeps the rate off the network: a state read with no rate cached
// asks for one behind it (#541), which would otherwise reach the real
// endpoint and land in whatever test runs next. And the tests run in a
// home of their own, never the user's real files.
func TestMain(m *testing.M) {
	// started by TestGatewayFixQuitsOnlyAMagpie as an older magpie
	if addr := os.Getenv("MAGPIE_TEST_FAKE_GATEWAY"); addr != "" {
		fakeOlderGateway(addr)
		return
	}
	// started by TestGatewayTakeOverSkipsAnotherAddress: a program
	// listening on the same port number at another address
	if addr := os.Getenv("MAGPIE_TEST_FAKE_LISTEN"); addr != "" {
		fakeListener(addr)
		return
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		addr := l.Addr().String()
		l.Close() // refused at once from here on
		fx.SetRateURL("http://" + addr + "/")
		os.Setenv("MAGPIE_NOTES_FEED", "http://"+addr+"/") // no test asks the site for notes
	}
	os.Exit(testenv.Run(m))
}

// fakeListener listens on addr and waits until its stdin closes: a program
// listening on the same port number at another address, which holds no port
// of ours (#7754).
func fakeListener(addr string) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		os.Exit(3)
	}
	defer ln.Close()
	fmt.Println("listening")
	io.Copy(io.Discard, os.Stdin)
}
