package mocks

import (
	"fmt"
	"slices"
	"sync"

	"go.uber.org/mock/gomock"
)

type RecordedLogger struct {
	Logger *MockLogger

	mu     sync.Mutex
	errors []string
}

func (r *RecordedLogger) Errors() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.errors)
}

func RecordingLogger(ctrl *gomock.Controller) *RecordedLogger {
	recorded := &RecordedLogger{Logger: NewMockLogger(ctrl)}
	recorded.Logger.EXPECT().Info(gomock.Any(), gomock.Any()).AnyTimes()
	recorded.Logger.EXPECT().Error(gomock.Any(), gomock.Any()).Do(func(msg string, args ...any) {
		recorded.mu.Lock()
		defer recorded.mu.Unlock()
		recorded.errors = append(recorded.errors, fmt.Sprint(append([]any{msg}, args...)...))
	}).AnyTimes()

	return recorded
}
