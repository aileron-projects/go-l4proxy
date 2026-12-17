# TCP server on a Unix abstract socket

## Overview

This example shows how to run a TCP server that listens on a Unix abstract socket.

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

Send requests to the abstract socket using curl.

```sh
curl --abstract-unix-socket 'example' http://localhost:8000/debug
```
