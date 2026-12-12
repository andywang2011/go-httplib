# go-httplib

[![test](https://github.com/andywang2011/go-httplib/actions/workflows/test.yml/badge.svg)](https://github.com/andywang2011/go-httplib/actions/workflows/test.yml)

HTTP client with structured outbound request logging, built for use with [go-logging](https://github.com/andywang2011/go-logging).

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

Runnable examples are in the `example_test.go` files and render on pkg.go.dev; run them with:

```bash
go test -run Example ./...
```

## License

MIT — see [LICENSE](LICENSE).
