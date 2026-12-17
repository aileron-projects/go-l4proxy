package tcp

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aileron-projects/go-l4proxy/internal"
)

var (
	// ErrServerClosed is a sentinel error returned by
	// [Server.ListenAndServe], [Server.ListenAndServeTLS], [Server.Serve]
	// and [Server.ServeTLS] after [Server.Close] or [Server.Shutdown]
	// has been called.
	ErrServerClosed = errors.New("go-l4proxy/tcp: Server closed")
	// ErrAbortHandler is a sentinel panic value to abort a handler.
	// While any panic from ServeTCP aborts the response to the client,
	// panicking with ErrAbortHandler also suppresses logging of the error and stack trace.
	ErrAbortHandler = errors.New("go-l4proxy/tcp: abort Handler")
	// ErrSkipHandler is a sentinel error to skip serving a client connection.
	// If the Accept method of the [net.Listener] returns ErrSkipHandler along with
	// a non-nil connection, the connection is immediately closed and ServeTCP
	// is not called for it.
	ErrSkipHandler = errors.New("go-l4proxy/tcp: skip Handler")
)

// A Handler responds to a TCP request.
//
// ServeTCP is invoked in a new goroutine for each incoming connection.
// ServeTCP does not need to close the connection because the [Server]
// closes it after ServeTCP returns.
// If ServeTCP panics, the server (the caller of ServeTCP) assumes that
// the effect of the panic was isolated to the active connection.
// It recovers the panic, logs a stack trace to the server error log,
// and closes the network connection. Panicking [ErrAbortHandler] suppresses
// logging the error and stack traces.
type Handler interface {
	ServeTCP(ctx context.Context, conn net.Conn)
}

// The HandlerFunc type is an adapter to allow the use of
// ordinary functions as TCP handlers.
type HandlerFunc func(ctx context.Context, conn net.Conn)

// ServeTCP calls f(ctx, conn).
func (f HandlerFunc) ServeTCP(ctx context.Context, conn net.Conn) {
	f(ctx, conn)
}

// Server is a TCP server.
type Server struct {
	// Addr is the address to listen to.
	// A network prefix "tcp", "tcp4", "tcp6", "unix" or "unixpacket"
	// can be specified in the form "<PREFIX>://<ADDRESS>".
	// For example, "tcp4://localhost:8080".
	// "tcp" is assumed when no network prefix is given.
	// Addr is used by [Server.ListenAndServe] and [Server.ListenAndServeTLS].
	Addr string

	// Handler to invoke.
	// Handler must not be nil.
	Handler Handler

	// TLSConfig optionally provides a TLS configuration for use
	// by ServeTLS and ListenAndServeTLS. Note that this value is
	// cloned by ServeTLS and ListenAndServeTLS, so it's not
	// possible to modify the configuration with methods like
	// tls.Config.SetSessionTicketKeys. To use
	// SetSessionTicketKeys, use Server.Serve with a TLS Listener instead.
	TLSConfig *tls.Config

	// BaseContext optionally specifies a function that returns
	// the base context for incoming connections on this server.
	// The provided Listener is the specific Listener that's
	// about to start accepting connections.
	// If BaseContext is nil, the default is context.Background().
	// If non-nil, it must return a non-nil context.
	BaseContext func(net.Listener) context.Context

	// PanicHandler optionally handles panics in the Handler.
	// The recovered value, which is always non-nil, and the remote and
	// local addresses are provided. If PanicHandler is set, the default
	// logging of stack traces is skipped. Note that the sentinel error
	// [ErrAbortHandler] is also passed to the PanicHandler.
	PanicHandler func(recovered any, remote, local net.Addr)

	shutdown  atomic.Bool
	listeners internal.CloserStore[*ocListener]
	conns     internal.CloserStore[*ocConn]

	// serveNotify notifies that the inner listener is working
	// and Server.Serve has been called.
	// serveNotify is used for testing.
	serveNotify chan struct{}
}

// ListenAndServe listens on the TCP network address s.Addr and then calls
// [Server.Serve] with handler to handle incoming connections.
//
// ListenAndServe always returns a non-nil error.
// After [Server.Shutdown] or [Server.Close], the returned error is [ErrServerClosed].
func (s *Server) ListenAndServe() error {
	if s.shutdown.Load() {
		return ErrServerClosed
	}
	ln, err := newListener(s.Addr)
	if err != nil {
		return err
	}
	return s.Serve(ln)
}

// ListenAndServeTLS listens on the TCP network address s.Addr and then calls
// [Server.ServeTLS] with handler to handle incoming TLS connections.
//
// Filenames containing a certificate and matching private key for the server
// must be provided if neither the Server's TLSConfig.Certificates nor TLSConfig.GetCertificate
// are populated. If the certificate is signed by a certificate authority, the certFile
// should be the concatenation of the server's certificate, any intermediates, and the CA's certificate.
//
// ListenAndServeTLS always returns a non-nil error.
// After [Server.Shutdown] or [Server.Close], the returned error is [ErrServerClosed].
func (s *Server) ListenAndServeTLS(certFile, keyFile string) error {
	if s.shutdown.Load() {
		return ErrServerClosed
	}
	ln, err := newListener(s.Addr)
	if err != nil {
		return err
	}
	return s.ServeTLS(ln, certFile, keyFile)
}

// ServeTLS accepts incoming connections on the Listener l, creating a new
// service goroutine for each. The service goroutines perform the TLS handshake
// and then call s.Handler to handle the connections.
//
// Filenames containing a certificate and matching private key for the server
// must be provided if neither the Server's TLSConfig.Certificates nor TLSConfig.GetCertificate
// are populated. If the certificate is signed by a certificate authority, the certFile
// should be the concatenation of the server's certificate, any intermediates, and the CA's certificate.
//
// ServeTLS always returns a non-nil error.
// After [Server.Shutdown] or [Server.Close], the returned error is [ErrServerClosed].
func (s *Server) ServeTLS(l net.Listener, certFile, keyFile string) error {
	if s.shutdown.Load() {
		return ErrServerClosed
	}
	var config *tls.Config
	if s.TLSConfig != nil {
		config = s.TLSConfig.Clone()
	} else {
		config = &tls.Config{}
	}
	if certFile != "" || keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return err
		}
		config.Certificates = append(config.Certificates, cert)
	}
	l = tls.NewListener(l, config)
	return s.Serve(l)
}

// Serve accepts incoming connections on the Listener l, creating a new
// service goroutine for each. The service goroutines call s.Handler
// to handle the connections.
//
// Serve always returns a non-nil error.
// After [Server.Shutdown] or [Server.Close], the returned error is [ErrServerClosed].
func (s *Server) Serve(l net.Listener) error {
	if s.shutdown.Load() {
		return ErrServerClosed
	}

	ctx := context.Background()
	if bc := s.BaseContext; bc != nil {
		ctx = bc(l)
	}

	ocl := &ocListener{Listener: l}
	s.listeners.Store(ocl)
	defer func() {
		_ = ocl.Close()
		s.listeners.Delete(ocl) // Delete after close.
	}()

	if s.serveNotify != nil {
		s.serveNotify <- struct{}{}
	}

	wait := int64(1)
	for {
		conn, err := ocl.Accept()
		if err != nil {
			if err == ErrSkipHandler {
				_ = conn.Close()
				continue
			}
			if s.shutdown.Load() { // Error is caused by shutdown.
				return ErrServerClosed
			}
			// Check if this is caused by timeout or not. [net.Error] implements the interface.
			if to, ok := err.(interface{ Timeout() bool }); ok && to.Timeout() {
				wait = min(wait*2, 1<<9) // Up to 512 msec.
				time.Sleep(time.Duration(wait) * time.Millisecond)
				continue
			}
			return err
		}
		wait = 1 // Reset
		go s.serve(ctx, conn)
	}
}

func (s *Server) serve(ctx context.Context, conn net.Conn) {
	defer func() {
		err := recover()
		if err == nil {
			return
		}
		if ph := s.PanicHandler; ph != nil {
			ph(err, conn.RemoteAddr(), conn.LocalAddr())
			return
		}
		if err != ErrAbortHandler {
			buf := make([]byte, 64<<10)
			buf = buf[:runtime.Stack(buf, false)]
			log.Printf("go-l4proxy/tcp: panic serving %v: %v\n%s", conn.RemoteAddr(), err, buf)
		}
	}()

	occ := &ocConn{Conn: conn}
	s.conns.Store(occ)
	defer func() {
		_ = occ.Close()
		s.conns.Delete(occ) // Delete after close.
	}()
	s.Handler.ServeTCP(ctx, occ)
}

// Close immediately closes all active [net.Listener]s and connections.
// For a graceful shutdown, use [Server.Shutdown].
//
// When Close is called, [Server.Serve], [Server.ServeTLS], [Server.ListenAndServe]
// and [Server.ListenAndServeTLS] immediately return [ErrServerClosed].
//
// Once Close has been called on a server, it may not be reused;
// future calls to methods such as [Server.Serve] will return [ErrServerClosed].
func (s *Server) Close() error {
	s.shutdown.Store(true)
	err1 := s.listeners.CloseAll()
	err2 := s.conns.CloseAll()
	return cmp.Or(err1, err2)
}

// Shutdown gracefully shuts down the server without interrupting any active connections.
// Shutdown works by first closing all open [net.Listener]s,
// and then waiting for all connections to be closed.
// If the provided context expires before the shutdown is complete, Shutdown returns
// the context's error. Otherwise, it returns the errors returned from closing the
// Server's underlying Listener(s), joined with [errors.Join].
//
// When Shutdown is called, [Server.Serve], [Server.ServeTLS], [Server.ListenAndServe]
// and [Server.ListenAndServeTLS] immediately return [ErrServerClosed].
// Make sure the program doesn't exit and waits instead for Shutdown to return.
//
// Once Shutdown has been called on a server, it may not be reused;
// future calls to methods such as [Server.Serve] will return [ErrServerClosed].
func (s *Server) Shutdown(ctx context.Context) error {
	if s.shutdown.Swap(true) {
		return ErrServerClosed
	}
	err := s.listeners.CloseAll()
	for s.conns.Length() > 0 {
		select {
		case <-time.After(100 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

func newListener(addr string) (ln net.Listener, err error) {
	network, address := internal.ParseNetAddr(addr)
	switch network {
	case "":
		network = "tcp" // Assume "tcp".
		fallthrough
	case "tcp", "tcp4", "tcp6":
		laddr, resolvErr := net.ResolveTCPAddr(network, address)
		if resolvErr != nil {
			return nil, resolvErr
		}
		return net.ListenTCP(network, laddr)
	case "unix", "unixpacket":
		laddr := &net.UnixAddr{Name: address, Net: network}
		return net.ListenUnix(network, laddr)
	default:
		var lc net.ListenConfig
		return lc.Listen(context.Background(), "tcp", addr) // Fallback. May be invalid addr.
	}
}

// ocListener is a once-close Listener that wraps
// a [net.Listener], protecting it from multiple Close calls.
// It also removes the socket file of a Unix pathname socket on Close.
type ocListener struct {
	net.Listener
	once     sync.Once
	closeErr error
}

func (oc *ocListener) Close() error {
	oc.once.Do(func() {
		oc.closeErr = oc.Listener.Close()
		addr := oc.Addr()
		if _, ok := addr.(*net.UnixAddr); !ok {
			return // Not a Unix socket.
		}
		address := addr.String()
		if len(address) > 0 && address[0] == '@' {
			return // Abstract socket.
		}
		_ = os.Remove(address) // Remove socket file.
	})
	return oc.closeErr
}

// ocConn is a once-close Conn that wraps a [net.Conn],
// protecting it from multiple Close calls.
type ocConn struct {
	net.Conn
	once     sync.Once
	closeErr error
}

func (oc *ocConn) Close() error {
	oc.once.Do(func() {
		oc.closeErr = oc.Conn.Close()
	})
	return oc.closeErr
}
