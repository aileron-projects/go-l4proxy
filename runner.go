package l4proxy

import (
	"context"
	"errors"
	"time"
)

// ErrShutdownTimeout is returned when a graceful shutdown times out.
var ErrShutdownTimeout = errors.New("go-l4proxy/l4proxy: shutdown timeout")

// ServerRunner runs a server with support for graceful shutdown.
//
// Example:
//
//	svr := &http.Server{Addr: ":8080"}
//	r := &ServerRunner{
//		Serve:           svr.ListenAndServe,
//		Shutdown:        svr.Shutdown,
//		Close:           svr.Close,
//		ShutdownTimeout: 30 * time.Second,
//	}
//
//	sigCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
//	defer cancel()
//
//	if err := r.Run(sigCtx); err != nil {
//		panic(err)
//	}
type ServerRunner struct {
	// Serve starts a server.
	// Serve must block until the server is closed.
	// Serve must not be nil.
	Serve func() error
	// Shutdown gracefully shuts down the server.
	// Shutdown must not be nil.
	// It is called only when the context given to
	// [ServerRunner.Run] is done.
	// Otherwise, Shutdown is not called even if the server has exited.
	// Typically, [net/http.Server.Shutdown] is set.
	Shutdown func(context.Context) error
	// Close immediately closes the server.
	// Unlike Shutdown, it should not block.
	// Close, if non-nil, is called only when the shutdown times out.
	// Typically, [net/http.Server.Close] is set.
	// Note that [net/http.Server.Shutdown] does not close the remaining
	// connections when the shutdown times out, but ServerRunner tries to
	// close them by calling Close.
	Close func() error
	// ShutdownTimeout is the shutdown timeout duration.
	// ShutdownTimeout == 0 means no timeout.
	// ShutdownTimeout < 0 means the shutdown times out immediately.
	ShutdownTimeout time.Duration
}

// Run runs the server.
// The server is shut down when sigCtx is done.
// It returns a non-nil error if r.Serve returns a non-nil error.
// If the shutdown times out, [ErrShutdownTimeout] is returned.
func (r *ServerRunner) Run(sigCtx context.Context) error {
	shutdownError := make(chan error, 1)
	cancelShutdown := make(chan struct{})

	go func() {
		select {
		case <-sigCtx.Done(): // May be SigTerm, SigInt, etc.
		case <-cancelShutdown: // Graceful shutdown canceled due to server error.
			return
		}
		shutdownCtx := context.WithoutCancel(sigCtx)
		if timeout := r.ShutdownTimeout; timeout != 0 {
			timeoutCtx, cancel := context.WithTimeoutCause(shutdownCtx, timeout, ErrShutdownTimeout)
			defer cancel()
			shutdownCtx = timeoutCtx
		}
		err := r.Shutdown(shutdownCtx) // Graceful shutdown.
		if context.Cause(shutdownCtx) == ErrShutdownTimeout {
			err = ErrShutdownTimeout
			if closeFn := r.Close; closeFn != nil {
				_ = closeFn() // Force close the server.
			}
		}
		shutdownError <- err
	}()

	err := r.Serve()
	select {
	case <-sigCtx.Done():
		return <-shutdownError // Shutdown is in progress.
	default:
		close(cancelShutdown)
		return err
	}
}
