package app

import (
	"context"
	"time"
)

func (a *App) DrainWithin(limit time.Duration) { a.drain = limit }

func (a *App) SweepEvery(pause time.Duration) { a.pause = pause }

func (a *App) Sweep(ctx context.Context) error { return a.sweep(ctx) }
