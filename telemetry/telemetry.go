// Package telemetry carries bounded, content-free operation observations through
// a request context. It does not retain observations or install a global hook.
package telemetry

import (
	"context"
	"time"
)

type Kind uint8

const (
	CacheRead Kind = iota
	CacheWrite
	CacheDelete
	CacheClear
	CacheAdd
	CacheCounter
	MailSend
	ViewRender
	SessionRead
	SessionWrite
	SessionRenew
	SessionClear
	LogDebug
	LogInfo
	LogWarn
	LogError
	KindCount
)

type Outcome uint8

const (
	Success Outcome = iota
	Miss
	Failure
)

type Observation struct {
	Kind Kind
	Outcome Outcome
	Duration time.Duration
}

type observerKey struct{}

func WithObserver(ctx context.Context, observe func(Observation)) context.Context {
	return context.WithValue(ctx, observerKey{}, observe)
}

// Begin returns a completion callback; without an observer it does not read
// the clock. Invoke the callback once, after the operation finishes.
func Begin(ctx context.Context, kind Kind) func(Outcome) {
	if ctx != nil {
		if observe, ok := ctx.Value(observerKey{}).(func(Observation)); ok && observe != nil {
			start := time.Now()
			return func(outcome Outcome) { observe(Observation{kind, outcome, time.Since(start)}) }
		}
	}
	return func(Outcome) {}
}

func Result(err error) Outcome {
	if err != nil { return Failure }
	return Success
}

func Lookup(found bool, err error) Outcome {
	if err != nil { return Failure }
	if !found { return Miss }
	return Success
}
