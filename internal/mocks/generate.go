package mocks

//go:generate go tool go.uber.org/mock/mockgen -destination=logger.go -package=mocks github.com/truewebber/gopkg/log Logger
//go:generate go tool go.uber.org/mock/mockgen -destination=testhelper.go -package=mocks go.uber.org/mock/gomock TestHelper
