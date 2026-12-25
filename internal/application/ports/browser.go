package ports

import "context"

// Browser shows a page to the user. Open returns once the page has been handed
// to the browser and does not wait for the browser to close.
type Browser interface {
	Open(ctx context.Context, url string) error
}
