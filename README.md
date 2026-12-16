# go-httplib

HTTP client with structured outbound request logging, built for use with [go-logging](https://github.com/andywang2011/go-logging).

[![Go Reference](https://pkg.go.dev/badge/github.com/andywang2011/go-httplib.svg)](https://pkg.go.dev/github.com/andywang2011/go-httplib)
[![test](https://github.com/andywang2011/go-httplib/actions/workflows/test.yml/badge.svg)](https://github.com/andywang2011/go-httplib/actions/workflows/test.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

## Install

```bash
go get github.com/andywang2011/go-httplib@latest
```

## Quick start

```go
client := httplib.NewClient(httplib.WithTimeout(5 * time.Second))
fmt.Println(client.Timeout > 0)
```

## Examples

Runnable examples are the `Example*` functions in `example_test.go`; they compile and run with the test suite and render on [pkg.go.dev](https://pkg.go.dev/github.com/andywang2011/go-httplib#pkg-examples).

## License

MIT — see [LICENSE](LICENSE).
