package ports

import "context"

// Clipboard replaces the content of the user's clipboard.
type Clipboard interface {
	Copy(ctx context.Context, content string) error
}
