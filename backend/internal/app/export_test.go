package app

import (
	"context"
	"time"

	agentgate "github.com/LunarLabsLLC/Ark/backend/internal/agents/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/runner"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

func (a *App) DrainWithin(limit time.Duration) { a.drain = limit }

func (a *App) SweepEvery(pause time.Duration) { a.pause = pause }

func (a *App) Sweep(ctx context.Context) error { return a.sweep(ctx) }

type Restic = approved

func NewRestic(gate gate.Gate, start func(context.Context, runner.Job, egress.Network, egress.Rules) engine.Result) Restic {
	return approved{gate, agentgate.New(agentapi.OrderKinds), start}
}

var BuildWith = build
