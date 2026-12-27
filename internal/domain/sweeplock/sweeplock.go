package sweeplock

import "context"

//go:generate go tool go.uber.org/mock/mockgen -destination=../../mocks/sweeplock.go -package=mocks -mock_names=Lock=MockSweepLock github.com/truewebber/eve-online-mcp/internal/domain/sweeplock Lock
type Lock interface {
	Try(ctx context.Context) (bool, error)
	Release(ctx context.Context) error
}
