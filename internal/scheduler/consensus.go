package scheduler

import (
	"context"

	"macro-collector/internal/model"
)

// ConsensusEvent handles the Forex Factory events of the common calendar
// (batch B10): nothing of ours is polled for them, so an event is done at
// its time. Their actual values, where there are any (PMI), come from
// Nasdaq's daily read, not from the event.
type ConsensusEvent struct{}

// Poll implements Handler.
func (ConsensusEvent) Poll(context.Context, model.ReleaseEvent) (bool, error) { return true, nil }

// Expire implements Expirer: never a timeout ("не получено").
func (ConsensusEvent) Expire(context.Context, model.ReleaseEvent) string { return model.StatusDone }
