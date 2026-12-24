package enndal

import (
	"net/http"
	"net/url"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/mtgban/go-mtgban/mtgban"
)

// buylistPause is how long a refused request waits before the next exit IP.
const buylistPause = time.Second

// poolRetries is how many more exit IPs a request tries. The buylist refuses
// about half the pool's, so 16 tries all fail about once in 65,000 requests.
const poolRetries = 15

// newBuylistClient goes out through the pool where there is one. A refusal
// holds for the exit IP, so a 429 goes again from the next one without its
// Retry-After.
func newBuylistClient(proxy *url.URL) *http.Client {
	if proxy == nil {
		return mtgban.NewHTTPClient()
	}
	return mtgban.NewHTTPClient(
		mtgban.WithHTTPProxy(proxy),
		mtgban.WithHTTPRetries(poolRetries),
		mtgban.WithHTTPBackoff(func(time.Duration, time.Duration, int, *http.Response) time.Duration {
			return buylistPause
		}),
		mtgban.WithHTTPErrorHandler(retryablehttp.PassthroughErrorHandler),
	)
}
