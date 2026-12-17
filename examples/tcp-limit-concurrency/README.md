# TCP server with a connection limit

## Overview

This example shows how to limit the number of concurrent TCP connections.

## Run the proxy

Run the proxy with the following command.

```sh
go run ./main.go
```

## Test

### Run upstream HTTP server

[fortio](https://github.com/fortio/fortio) is used as an upstream HTTP server here.

Upstream server:

```sh
fortio server -http-port 9000
```

### Send requests

Send concurrent requests from the fortio client to the proxy server.

```sh
fortio load -t 60s -qps 100 -c 15 http://localhost:8000?delay=3s
```

- `-t`: test duration
- `-qps`: queries per second
- `-c`: number of concurrent connections

### Check concurrency

Use `lsof` to check the number of concurrent connections on Linux.

```sh
lsof -i:8000
```

Note that Linux commands such as `netstat` and `ss`, as shown below, do not report the correct number of connections.
See also <https://github.com/golang/go/issues/36212#issuecomment-567838193>.

- `netstat -uant | grep ESTABLISHED | grep 8000 | wc`
- `ss -o state established "( dport = :8000 )" -np | wc`
