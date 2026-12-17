# TCP proxy with upstream TLS

## Overview

This example shows how to connect from the proxy to upstream TLS servers.

## Run the example

See the [../tcp-proxy/README.md](../tcp-proxy/README.md).

## Test cert files

- `cert.pem` is a self-signed server certificate.
- `key.pem` is the private key for the certificate.

The files were generated with [openssl](https://docs.openssl.org/master/man1/openssl-req/).

```bash
openssl req -newkey rsa:4096 -nodes -keyout key.pem -x509 -days 36500 -out cert.pem -addext 'subjectAltName = DNS:localhost,DNS:*.sock,IP:127.0.0.1' -subj '/CN=127.0.0.1'
```
