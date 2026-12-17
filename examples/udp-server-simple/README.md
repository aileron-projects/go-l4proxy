# Simple UDP server example

## Overview

This example shows how to run a simple UDP server.

## Run the server

Run the UDP server with the following command.

```sh
go run ./main.go
```

## Test

### Use `nc`

Send a UDP packet to the server.

```sh
echo -n 'hello' | nc -u 127.0.0.1 8000
```

or interactively:

```sh
nc -u 127.0.0.1 8000
```

### Use `socat`

Send a UDP packet to the server.

```sh
echo -n 'hello' | socat - UDP:127.0.0.1:8000
```

or interactively:

```sh
socat - UDP:127.0.0.1:8000
```
