package udp

import (
	"net"
	"sync"
	"sync/atomic"
)

// Conn is a virtual connection for UDP.
// A connection is bound to a remote address.
// Reads and writes are always from/to the
// bound remote address.
type Conn interface {
	// Read reads a datagram packet from the connection.
	// Received packets are those sent from the remote address.
	// If b is smaller than the received packet,
	// the rest of the packet is discarded without returning an error.
	Read(b []byte) (n int, err error)
	// Write writes a datagram packet to the connection.
	// Written packets are sent to the remote address.
	Write(b []byte) (n int, err error)
	// LocalAddr returns the local network address, if known.
	LocalAddr() net.Addr
	// RemoteAddr returns the remote network address, if known.
	RemoteAddr() net.Addr
	// Close closes the connection.
	// Calling [Conn.Read] or [Conn.Write] after Close is called
	// returns [net.ErrClosed].
	Close() error
}

// conn is a virtual UDP connection.
// It reads from and writes to the same remote address.
type conn struct {
	// pc is the PacketConn that this connection is
	// associated with. pc.WriteTo is used to write to
	// the bound remote address.
	pc net.PacketConn
	// raddr is the remote address that this connection writes to.
	raddr net.Addr
	// packets is the buffered channel to receive UDP packets from.
	// Received packets are the packets sent from the remote address.
	packets <-chan []byte
	// closed reports whether this connection is closed.
	// Once closed, subsequent reads and writes return [net.ErrClosed].
	closed atomic.Bool
	// channels stores packet channels with the key of raddr.String().
	// The entry must be deleted from the map when this connection is
	// closed.
	channels *sync.Map
}

func (c *conn) Read(b []byte) (n int, err error) {
	if c.closed.Load() {
		return 0, net.ErrClosed
	}
	packet := <-c.packets
	return copy(b, packet), nil
}

func (c *conn) Write(b []byte) (n int, err error) {
	if c.closed.Load() {
		return 0, net.ErrClosed
	}
	return c.pc.WriteTo(b, c.raddr)
}

func (c *conn) LocalAddr() net.Addr {
	return c.pc.LocalAddr()
}

func (c *conn) RemoteAddr() net.Addr {
	return c.raddr
}

func (c *conn) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	c.channels.Delete(c.raddr.String())
	return nil
}
