# TCP TLS server

## Overview

This example shows how to run a TLS server.

## Run the server

Run the server with the following command.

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

### Send TLS requests

TLS requests will reach the fortio server.

```sh
curl --cert cert.pem --key key.pem -k https://localhost:8000/debug
```

Non-TLS requests will be rejected.

```sh
curl http://localhost:8000/debug
```

## Test cert files

- `cert.pem` is a self-signed server certificate.
- `key.pem` is the private key for the certificate.

The files were generated with [openssl](https://docs.openssl.org/master/man1/openssl-req/).

```bash
openssl req -newkey rsa:4096 -nodes -keyout key.pem -x509 -days 36500 -out cert.pem -addext 'subjectAltName = DNS:localhost,DNS:*.sock,IP:127.0.0.1' -subj '/CN=127.0.0.1'
```
