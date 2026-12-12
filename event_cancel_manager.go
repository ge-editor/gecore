package gecore

import (
	"context"
	"sync"
)

type EventCancelManager struct {
	mu     sync.Mutex
	parent context.Context
	ctxMap map[string]context.Context
	cancel map[string]context.CancelFunc
}

func NewEventCancelManager(parent context.Context) *EventCancelManager {
	return &EventCancelManager{
		parent: parent,
		ctxMap: make(map[string]context.Context),
		cancel: make(map[string]context.CancelFunc),
	}
}

func (m *EventCancelManager) Rotate(key string) context.Context {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Stop the previous generation here
	if cancelFunc := m.cancel[key]; cancelFunc != nil {
		cancelFunc()
	}

	ctx, cancel := context.WithCancel(m.parent)

	m.ctxMap[key] = ctx
	m.cancel[key] = cancel

	return ctx
}
