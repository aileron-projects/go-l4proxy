package tcp

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"

	"github.com/aileron-projects/go-l4proxy/internal"
)

// ErrNoTarget indicates that no proxy target is specified.
var ErrNoTarget = errors.New("go-l4proxy/tcp: proxy target is not specified")

// NewProxy returns a new instance of [Proxy].
// The returned proxy forwards connections to the targets.
// If no targets are specified, NewProxy panics with [ErrNoTarget].
// Each target must be a valid TCP or Unix address.
// A target is selected in round-robin order without any health checks.
// Some examples of valid target addresses are listed below.
//
// Examples:
//   - "localhost:8080"
//   - "127.0.0.1:8080"
//   - "[::1]:8080"
//   - "tcp://127.0.0.1:8080"
//   - "tcp4://127.0.0.1:8080"
//   - "tcp6://[::1]:8080"
//   - "unix:///var/run/example.sock"
//   - "unix://@example"
//   - "unixpacket:///var/run/example.sock"
//   - "unixpacket://@example"
func NewProxy(targets ...string) *Proxy {
	if len(targets) == 0 {
		panic(ErrNoTarget)
	}
	return &Proxy{
		Dial: (&roundRobinDialer{addrs: targets, index: -1}).dial,
	}
}

// Proxy is a TCP proxy.
type Proxy struct {
	// Dial returns a new upstream connection
	// for the downstream connection dc.
	// Dial must not be nil, otherwise ServeTCP will panic.
	// If the returned err is nil, uc must not be nil and
	// if the returned err is non-nil, uc must be nil.
	Dial func(ctx context.Context, dc net.Conn) (uc net.Conn, err error)
	// ErrorHandler optionally handles errors.
	// The provided err is always non-nil.
	// The downstream and upstream connections are
	// provided as dc and uc, respectively.
	// uc can be nil when Dial returned an error.
	ErrorHandler func(dc, uc net.Conn, err error)
}

func (p *Proxy) handleError(dc, uc net.Conn, err error) {
	if err == nil {
		return
	}
	if eh := p.ErrorHandler; eh != nil {
		eh(dc, uc, err)
	}
}

// ServeTCP implements [Handler].
// It dials an upstream connection with p.Dial and copies data
// in both directions until both directions have finished.
func (p *Proxy) ServeTCP(ctx context.Context, conn net.Conn) {
	upConn, err := p.Dial(ctx, conn)
	if err != nil {
		p.handleError(conn, upConn, err)
		return
	}
	defer upConn.Close() // Ensure the upstream connection is closed.

	errChan := make(chan error)
	go copyBuf(conn, upConn, errChan) // downstream --> proxy --> upstream
	go copyBuf(upConn, conn, errChan) // downstream <-- proxy <-- upstream

	if err := <-errChan; err != nil {
		p.handleError(conn, upConn, err)
		return
	}
	if err := <-errChan; err != nil {
		p.handleError(conn, upConn, err)
		return
	}
}

// pool is the buffer pool.
var pool = sync.Pool{
	New: func() any {
		buf := make([]byte, 1<<14) // 16 KiB
		return &buf
	},
}

func copyBuf(dst io.Writer, src io.Reader, errChan chan<- error) {
	buf := *pool.Get().(*[]byte)
	defer pool.Put(&buf)
	_, err := io.CopyBuffer(dst, src, buf)
	errChan <- err
}

// roundRobinDialer dials the addresses
// in addrs in round-robin order.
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

func (d *roundRobinDialer) dial(_ context.Context, _ net.Conn) (net.Conn, error) {
	addr := d.next()
	network, address := internal.ParseNetAddr(addr)
	switch network {
	case "tcp", "tcp4", "tcp6":
		raddr, err := net.ResolveTCPAddr(network, address)
		if err != nil {
			return nil, err
		}
		return net.DialTCP(network, nil, raddr)
	case "unix", "unixpacket":
		raddr := &net.UnixAddr{Name: address, Net: network}
		return net.DialUnix(network, nil, raddr)
	default:
		var d net.Dialer
		return d.DialContext(context.Background(), "tcp", addr) // Fallback.
	}
}
