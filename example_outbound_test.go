package httplib_test

import (
	"fmt"
	"io"
	"net/http"

	"github.com/andywang2011/go-httplib"
	"github.com/andywang2011/go-logging"
)

// Outbound request that is logged with the caller's request context. It needs
// network access, so it is compiled but not run.
func ExampleNewClient_outbound() {
	if err := logging.SetupFromConfig(logging.Config{Output: logging.OutputFmt, AsyncSync: true}); err != nil {
		panic(err)
	}
	defer logging.Close()

	ctx := logging.NewContext("req-99", "demo", "GET /get", "fetch")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://example.com/", nil)
	if err != nil {
		panic(err)
	}
	resp, err := httplib.NewClient().Do(req)
	if err != nil {
		fmt.Println("request failed")
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("status=%d bytes=%d\n", resp.StatusCode, len(body))
}
