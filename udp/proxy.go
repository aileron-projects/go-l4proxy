package udp

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aileron-projects/go-l4proxy/internal"
)

// ErrNoTarget indicates that no proxy target is specified.
var ErrNoTarget = errors.New("go-l4proxy/udp: proxy target is not specified")

// NewProxy returns a new instance of [Proxy].
// The returned proxy forwards packets to the targets.
// If no targets are specified, NewProxy panics with [ErrNoTarget].
// Each target must be a valid UDP or Unix address.
// A target is selected in round-robin order without any health checks.
// Some examples of valid target addresses are listed below.
//
// Examples:
//   - "localhost:8080"
//   - "127.0.0.1:8080"
//   - "[::1]:8080"
//   - "udp://127.0.0.1:8080"
//   - "udp4://127.0.0.1:8080"
//   - "udp6://[::1]:8080"
//   - "unix:///var/run/example.sock"
//   - "unix://@example"
//   - "unixgram:///var/run/example.sock"
//   - "unixgram://@example"
func NewProxy(targets ...string) *Proxy {
	if len(targets) == 0 {
		panic(ErrNoTarget)
	}
	return &Proxy{
		Dial: (&roundRobinDialer{addrs: targets, index: -1}).dial,
	}
}

// Proxy is a UDP proxy.
type Proxy struct {
	// Dial returns a new upstream connection uc for the
	// new downstream connection dc.
	// The downstream connection dc must not be modified in Dial.
	// Dial must not be nil, otherwise ServeUDP will panic.
	// If the returned err is nil, uc must not be nil and
	// if the returned err is non-nil, uc must be nil.
	Dial func(ctx context.Context, dc Conn) (uc net.Conn, err error)
	// ErrorHandler optionally handles errors.
	// The provided err is always non-nil.
	// The downstream and upstream connections are
	// provided as dc and uc, respectively.
	// uc can be nil when Dial returned an error.
	ErrorHandler func(dc Conn, uc net.Conn, err error)
	// IdleTimeout is the idle timeout of the connection.
	// The connection is closed when no data has been received from
	// either the downstream or the upstream connection for this duration.
	// If zero or negative, the default of 10 seconds is used.
	IdleTimeout time.Duration
}

func (p *Proxy) handleError(dc Conn, uc net.Conn, err error) {
	if err == nil {
		return
	}
	if eh := p.ErrorHandler; eh != nil {
		eh(dc, uc, err)
	}
}

// ServeUDP implements [Handler].
// It dials an upstream connection with p.Dial and forwards packets
// in both directions until an error occurs or the idle timeout expires.
func (p *Proxy) ServeUDP(ctx context.Context, conn Conn) {
	timeout := p.IdleTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	upConn, err := p.Dial(ctx, conn)
	if err != nil {
		p.handleError(conn, upConn, err)
		return
	}
	defer upConn.Close() // Ensure the upstream connection is closed.

	var lastActive atomic.Pointer[time.Time]
	now := time.Now()
	lastActive.Store(&now)

	errChan := make(chan error)
	go copyBuf(conn, upConn, errChan, &lastActive) // downstream --> proxy --> upstream
	go copyBuf(upConn, conn, errChan, &lastActive) // downstream <-- proxy <-- upstream

	for {
		select {
		case <-time.After(timeout):
			if time.Since(*lastActive.Load()) > timeout {
				return
			}
		case err = <-errChan:
			p.handleError(conn, upConn, err)
			return
		}
	}
}

func copyBuf(dst io.Writer, src io.Reader, errChan chan<- error, active *atomic.Pointer[time.Time]) {
	buf := make([]byte, mtu)
	for {
		nr, err := src.Read(buf)
		if nr > 0 {
			now := time.Now()
			active.Store(&now)
			nw, ew := dst.Write(buf[:nr])
			if ew != nil || nr != nw {
				errChan <- cmp.Or(ew, io.ErrShortWrite)
				return
			}
		}
		if err != nil {
			if err == io.EOF {
				err = nil
			}
			errChan <- err
			return
		}
	}
}

// roundRobinDialer dials the addresses in addrs
// in round-robin order.
// It does not perform any health checks.
type roundRobinDialer struct {
	mu    sync.Mutex
	index int
	addrs []string
}

func (d *roundRobinDialer) next() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.index++
	if d.index >= len(d.addrs) {
		d.index = 0
	}
	return d.addrs[d.index]
}

func (d *roundRobinDialer) dial(_ context.Context, _ Conn) (net.Conn, error) {
	addr := d.next()
	network, address := internal.ParseNetAddr(addr)
	switch network {
	case "udp", "udp4", "udp6":
		raddr, err := net.ResolveUDPAddr(network, address)
		if err != nil {
			return nil, err
		}
		return net.DialUDP(network, nil, raddr)
	case "unix", "unixgram":
		network = "unixgram"
		raddr := &net.UnixAddr{Name: address, Net: network}
		return net.DialUnix(network, nil, raddr)
	default:
		var d net.Dialer
		return d.DialContext(context.Background(), "udp", addr) // Fallback.
	}
}
