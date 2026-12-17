package udp

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aileron-projects/go-tester"
)

func TestNewProxy(t *testing.T) {
	t.Parallel()
	t.Run("no targets", func(t *testing.T) {
		defer func() {
			r := recover()
			tester.AssertEqual(t, r.(error), ErrNoTarget)
		}()
		NewProxy()
	})
	t.Run("with targets", func(t *testing.T) {
		p := NewProxy("foo", "bar")
		tester.AssertEqual(t, true, p.Dial != nil)
	})
}

func TestRoundRobinDialer(t *testing.T) {
	t.Parallel()
	t.Run("test next", func(t *testing.T) {
		rrd := &roundRobinDialer{
			index: -1,
			addrs: []string{"addr1", "addr2", "addr3"},
		}
		got := []string{}
		for range 6 {
			got = append(got, rrd.next())
		}
		want := []string{"addr1", "addr2", "addr3", "addr1", "addr2", "addr3"}
		tester.AssertDeepEqual(t, want, got)
	})
	t.Run("invalid udp address", func(t *testing.T) {
		rrd := &roundRobinDialer{addrs: []string{"udp://12345"}}
		conn, err := rrd.dial(context.Background(), nil)
		tester.AssertEqual(t, nil, conn)
		_, ok := err.(*net.AddrError)
		tester.AssertEqual(t, true, ok)
	})
	t.Run("dial udp", func(t *testing.T) {
		pc, _ := net.ListenPacket("udp4", ":0")
		defer pc.Close()
		rrd := &roundRobinDialer{addrs: []string{"udp4://" + pc.LocalAddr().String()}}
		conn, err := rrd.dial(context.Background(), nil)
		tester.AssertEqual(t, nil, err)
		conn.Close()
	})
	t.Run("dial unix", func(t *testing.T) {
		// Dial fails because no socket exists at the path.
		s := filepath.Join(os.TempDir(), "test.sock")
		rrd := &roundRobinDialer{addrs: []string{"unixgram://" + s}}
		_, err := rrd.dial(context.Background(), nil)
		_, ok := err.(*net.OpError)
		tester.AssertEqual(t, true, ok)
	})
	t.Run("dial fallback", func(t *testing.T) {
		pc, _ := net.ListenPacket("udp", ":0")
		defer pc.Close()
		rrd := &roundRobinDialer{addrs: []string{pc.LocalAddr().String()}}
		conn, err := rrd.dial(context.Background(), nil)
		tester.AssertEqual(t, nil, err)
		conn.Close()
	})
}

func TestProxy_handleError(t *testing.T) {
	t.Parallel()
	t.Run("handle non-nil", func(t *testing.T) {
		var got error
		var called bool
		p := &Proxy{
			ErrorHandler: func(dc Conn, uc net.Conn, err error) {
				called = true
				got = err
			},
		}
		p.handleError(nil, nil, io.EOF)
		tester.AssertEqual(t, true, called)
		tester.AssertEqualErr(t, io.EOF, got)
	})
	t.Run("handle nil", func(t *testing.T) {
		var got error
		var called bool
		p := &Proxy{
			ErrorHandler: func(dc Conn, uc net.Conn, err error) {
				called = true
				got = err
			},
		}
		p.handleError(nil, nil, nil)
		tester.AssertEqual(t, false, called)
		tester.AssertEqualErr(t, nil, got)
	})
}

type testProxyConn struct {
	net.Conn
	reader io.Reader
	writer io.Writer
	closed bool
}

func (c *testProxyConn) Read(p []byte) (n int, err error) {
	return c.reader.Read(p)
}

func (c *testProxyConn) Write(p []byte) (n int, err error) {
	return c.writer.Write(p)
}

func (c *testProxyConn) Close() error {
	c.closed = true
	return nil
}

type timeoutReader struct {
	eof   *atomic.Bool
	sleep time.Duration
}

func (r *timeoutReader) Read(p []byte) (n int, err error) {
	time.Sleep(r.sleep)
	if r.eof != nil && r.eof.Load() {
		return 0, io.EOF
	}
	return copy(p, []byte("test")), nil
}

func TestProxy(t *testing.T) {
	t.Parallel()
	t.Run("proxy successfully finish", func(t *testing.T) {
		dWriter := bytes.NewBuffer(nil)
		dConn := &testProxyConn{
			reader: strings.NewReader("downstream data"),
			writer: dWriter,
		}
		uWriter := bytes.NewBuffer(nil)
		uConn := &testProxyConn{
			reader: strings.NewReader("upstream data"),
			writer: uWriter,
		}
		var handledErr error
		p := &Proxy{
			Dial: func(ctx context.Context, dc Conn) (uc net.Conn, err error) {
				return uConn, nil
			},
			ErrorHandler: func(dc Conn, uc net.Conn, err error) { handledErr = cmp.Or(handledErr, err) },
		}
		p.ServeUDP(context.Background(), dConn)
		for dWriter.Len() == 0 || uWriter.Len() == 0 {
			time.Sleep(100 * time.Millisecond) // Wait until both are written.
		}
		tester.AssertEqual(t, "upstream data", dWriter.String())
		tester.AssertEqual(t, "downstream data", uWriter.String())
		tester.AssertEqual(t, true, uConn.closed)
		tester.AssertEqual(t, false, dConn.closed)
		tester.AssertEqualErr(t, nil, handledErr)
	})
	t.Run("dial error", func(t *testing.T) {
		var handledErr error
		p := &Proxy{
			Dial: func(ctx context.Context, dc Conn) (uc net.Conn, err error) {
				return nil, net.ErrClosed
			},
			ErrorHandler: func(dc Conn, uc net.Conn, err error) { handledErr = err },
		}
		p.ServeUDP(context.Background(), nil)
		tester.AssertEqualErr(t, net.ErrClosed, handledErr)
	})
	t.Run("read error", func(t *testing.T) {
		dWriter := bytes.NewBuffer(nil)
		dConn := &testProxyConn{
			reader: tester.MaxErrorReader(strings.NewReader("downstream data"), 10),
			writer: dWriter,
		}
		uWriter := bytes.NewBuffer(nil)
		uConn := &testProxyConn{
			reader: tester.MaxErrorReader(strings.NewReader("upstream data"), 8),
			writer: uWriter,
		}
		var handledErr error
		p := &Proxy{
			Dial: func(ctx context.Context, dc Conn) (uc net.Conn, err error) {
				return uConn, nil
			},
			ErrorHandler: func(dc Conn, uc net.Conn, err error) { handledErr = err },
		}
		p.ServeUDP(context.Background(), dConn)
		for dWriter.Len() == 0 || uWriter.Len() == 0 {
			time.Sleep(100 * time.Millisecond) // Wait until both are written.
		}
		tester.AssertEqual(t, "upstream", dWriter.String())
		tester.AssertEqual(t, "downstream", uWriter.String())
		tester.AssertEqual(t, true, uConn.closed)
		tester.AssertEqual(t, false, dConn.closed)
		tester.AssertEqualErr(t, tester.ErrMaxRead, handledErr)
	})
	t.Run("short write", func(t *testing.T) {
		dWriter := tester.MaxErrorWriter(8)
		dConn := &testProxyConn{
			reader: strings.NewReader("downstream data"),
			writer: dWriter,
		}
		uWriter := tester.MaxErrorWriter(10)
		uConn := &testProxyConn{
			reader: strings.NewReader("upstream data"),
			writer: uWriter,
		}
		var handledErr error
		p := &Proxy{
			Dial: func(ctx context.Context, dc Conn) (uc net.Conn, err error) {
				return uConn, nil
			},
			ErrorHandler: func(dc Conn, uc net.Conn, err error) { handledErr = err },
		}
		p.ServeUDP(context.Background(), dConn)
		for len(dWriter.Bytes()) == 0 || len(uWriter.Bytes()) == 0 {
			time.Sleep(100 * time.Millisecond) // Wait until both are written.
		}
		tester.AssertEqual(t, "upstream", dWriter.String())
		tester.AssertEqual(t, "downstream", uWriter.String())
		tester.AssertEqual(t, true, uConn.closed)
		tester.AssertEqual(t, false, dConn.closed)
		tester.AssertEqualErr(t, tester.ErrMaxWritten, handledErr)
	})
	t.Run("timeout", func(t *testing.T) {
		var eof atomic.Bool
		dConn := &testProxyConn{
			reader: &timeoutReader{sleep: 100 * time.Millisecond, eof: &eof},
			writer: bytes.NewBuffer(nil),
		}
		uConn := &testProxyConn{
			reader: &timeoutReader{sleep: 100 * time.Millisecond, eof: &eof},
			writer: bytes.NewBuffer(nil),
		}
		p := &Proxy{
			Dial: func(ctx context.Context, dc Conn) (uc net.Conn, err error) {
				return uConn, nil
			},
			IdleTimeout: 10 * time.Millisecond,
		}
		p.ServeUDP(context.Background(), dConn)
		eof.Store(true) // Close goroutine
		tester.AssertEqual(t, true, uConn.closed)
		tester.AssertEqual(t, false, dConn.closed)
	})
}
