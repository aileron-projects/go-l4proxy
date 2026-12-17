<!-- markdownlint-disable MD033 MD041 -->

<div align="center">

[![Release](https://img.shields.io/github/v/release/aileron-projects/go-l4proxy?sort=semver)](https://github.com/aileron-projects/go-l4proxy/releases)
[![Reference](https://pkg.go.dev/badge/github.com/aileron-projects/go-l4proxy.svg)](https://pkg.go.dev/github.com/aileron-projects/go-l4proxy)
[![Test](https://github.com/aileron-projects/go-l4proxy/actions/workflows/test.yaml/badge.svg)](https://github.com/aileron-projects/go-l4proxy/actions/workflows/test.yaml)
[![Wiki](https://img.shields.io/badge/-DeepWiki-grey?logo=github)](https://deepwiki.com/aileron-projects/go-l4proxy)
[![Insights](https://img.shields.io/badge/-OSS%20Insights-grey?logo=github)](https://deps.dev/go/github.com%2Faileron-projects%2Fgo-l4proxy)

</div>

# go-l4proxy

**Layer 4 (TCP and UDP) proxy servers and library for Go.**

## Features

- TCP and UDP servers with an API similar to `net/http` (`Handler`, `HandlerFunc`, `Serve`, `Shutdown`, `Close`)
- TCP and UDP proxies with round-robin load balancing over multiple targets
- Listen and dial on TCP/UDP, IPv4/IPv6 and Unix sockets (path and abstract)
- TLS termination for TCP servers, and customizable upstream dialing (e.g. TLS to upstream)
- Works with any `net.Listener` / `net.PacketConn`, so IP filtering or connection limits can be plugged in
- Graceful shutdown helper (`l4proxy.ServerRunner`)
- Panic recovery in handlers

## Installation

```sh
go get github.com/aileron-projects/go-l4proxy
```

Requires Go 1.26 or later (see [go.mod](./go.mod)).

## Quick start

### TCP proxy

```go
svr := &tcp.Server{
    Addr:    ":8000",
    Handler: tcp.NewProxy("localhost:9000", "localhost:9001"), // Round-robin.
}

if err := svr.ListenAndServe(); err != nil && err != tcp.ErrServerClosed {
    log.Fatal(err)
}
```

Use `ListenAndServeTLS(certFile, keyFile)` instead to terminate TLS.

### UDP proxy

```go
svr := &udp.Server{
    Addr:    ":8000",
    Handler: udp.NewProxy("localhost:9000"),
}

if err := svr.ListenAndServe(); err != nil && err != udp.ErrServerClosed {
    log.Fatal(err)
}
```

The UDP server creates a virtual connection (`udp.Conn`) per client address.
The UDP proxy closes it after `Proxy.IdleTimeout` of inactivity (10 seconds by default).

### Custom handler

Any `Handler` can be served, not only proxies.

```go
svr := &tcp.Server{
    Addr: ":8000",
    Handler: tcp.HandlerFunc(func(ctx context.Context, conn net.Conn) {
        _, _ = io.Copy(conn, conn) // Echo. The server closes conn after return.
    }),
}
```

`udp.HandlerFunc` works the same way with `udp.Conn`.

### Graceful shutdown

```go
runner := &l4proxy.ServerRunner{
    Serve:           svr.ListenAndServe,
    Shutdown:        svr.Shutdown,
    Close:           svr.Close, // Called on shutdown timeout.
    ShutdownTimeout: 10 * time.Second,
}

ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
defer cancel()

if err := runner.Run(ctx); err != nil {
    log.Fatal(err)
}
```

## Addresses

Server `Addr` and proxy targets accept an optional network prefix in the form `<network>://<address>`.
Without a prefix, `tcp` or `udp` is assumed.

| Package | Networks                                  | Examples                                                   |
| :------ | :---------------------------------------- | :--------------------------------------------------------- |
| `tcp`   | `tcp`, `tcp4`, `tcp6`, `unix`, `unixpacket` | `localhost:8000`, `tcp6://[::1]:8000`, `unix:///var/run/example.sock` |
| `udp`   | `udp`, `udp4`, `udp6`, `unixgram`         | `localhost:8000`, `udp4://127.0.0.1:8000`, `unixgram://@example` |

Addresses starting with `@` are Unix abstract sockets (Linux only).

## Customization

- **Upstream dialing**: set `Proxy.Dial` to choose targets or dial with TLS.
  See [examples/tcp-proxy-tls](./examples/tcp-proxy-tls).
- **Error handling**: set `Proxy.ErrorHandler` to log or count proxy errors.
- **Listeners**: pass your own `net.Listener` / `net.PacketConn` to `Server.Serve` to add
  IP filtering ([go-ipfilter](https://github.com/aileron-projects/go-ipfilter)) or concurrency limits
  ([netutil.LimitListener](https://pkg.go.dev/golang.org/x/net/netutil#LimitListener)).
- **Server hooks**: `Server.BaseContext` and `Server.PanicHandler`.

See [GoDoc](https://pkg.go.dev/github.com/aileron-projects/go-l4proxy) for the full API.

## Docs & Examples

- [GoDoc](https://pkg.go.dev/github.com/aileron-projects/go-l4proxy)
- Examples in [examples/](./examples/):

| Example                                                          | Description                         |
| :--------------------------------------------------------------- | :---------------------------------- |
| [tcp-proxy](./examples/tcp-proxy)                                | TCP proxy                           |
| [tcp-proxy-tls](./examples/tcp-proxy-tls)                        | TCP proxy with TLS to upstream      |
| [tcp-server-simple](./examples/tcp-server-simple)                | TCP server with a custom handler    |
| [tcp-server-runner](./examples/tcp-server-runner)                | TCP server with graceful shutdown   |
| [tcp-server-tls](./examples/tcp-server-tls)                      | TCP server with TLS termination     |
| [tcp-server-whitelist](./examples/tcp-server-whitelist)          | TCP server with IP whitelist        |
| [tcp-limit-concurrency](./examples/tcp-limit-concurrency)        | TCP server with a connection limit  |
| [tcp-socket-abstract](./examples/tcp-socket-abstract)            | TCP server on a Unix abstract socket |
| [tcp-socket-path](./examples/tcp-socket-path)                    | TCP server on a Unix path socket    |
| [udp-proxy](./examples/udp-proxy)                                | UDP proxy                           |
| [udp-server-simple](./examples/udp-server-simple)                | UDP server with a custom handler    |
| [udp-server-runner](./examples/udp-server-runner)                | UDP server with graceful shutdown   |
| [udp-server-whitelist](./examples/udp-server-whitelist)          | UDP server with IP whitelist        |
| [udp-socket-abstract](./examples/udp-socket-abstract)            | UDP server on a Unix abstract socket |
| [udp-socket-path](./examples/udp-socket-path)                    | UDP server on a Unix path socket    |

## License

[Apache License 2.0](./LICENSE)
