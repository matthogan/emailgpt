package worker

import "github.com/matthogan/emailgpt/internal/store"

type EventBus struct {
	RequestIngested chan store.OutboxEvent
	ResponseReady   chan store.OutboxEvent
	Nudge           chan struct{}
}

func NewEventBus(size int) *EventBus {
	return &EventBus{
		RequestIngested: make(chan store.OutboxEvent, size),
		ResponseReady:   make(chan store.OutboxEvent, size),
		Nudge:           make(chan struct{}, 1),
	}
}

func (b *EventBus) Notify() {
	select {
	case b.Nudge <- struct{}{}:
	default:
	}
}
