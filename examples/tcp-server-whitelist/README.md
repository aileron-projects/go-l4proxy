# TCP server with IP whitelist

## Overview

This example shows how to run a TCP server with an IP whitelist.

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

Requests from `127.0.0.1` will be rejected.

```sh
curl --interface 127.0.0.1 localhost:8000/debug
```

Requests from `127.0.0.2` and `127.0.0.3` will be allowed.

```sh
curl --interface 127.0.0.2 localhost:8000/debug
```

```sh
curl --interface 127.0.0.3 localhost:8000/debug
```
