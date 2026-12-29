package app

import "time"

func (a *App) DrainWithin(limit time.Duration) { a.drain = limit }
