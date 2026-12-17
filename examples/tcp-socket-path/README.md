# TCP server on a Unix path socket

## Overview

This example shows how to run a TCP server that listens on a Unix path socket.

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

Send requests to the path socket using curl.

```sh
curl --unix-socket '/var/run/example.sock' http://localhost:8000/debug
```
