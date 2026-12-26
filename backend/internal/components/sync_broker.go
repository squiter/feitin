package components

import (
	"sync"

	"github.com/squiter/feitin/backend/internal/models"
)

// SyncEvent is a lightweight cursor nudge pushed over SSE to connected clients.
type SyncEvent struct {
	Cursor        int64
	Visibility    models.ProjectVisibility
	OwnerUserID   string
	MemberUserIDs []string
}

type syncSubscriber struct {
	userID string
	scope  models.AccountScope
	ch     chan SyncEvent
}

// SyncBroker fans out visibility-scoped sync cursor nudges to active SSE listeners.
type SyncBroker struct {
	mu          sync.RWMutex
	nextID      uint64
	subscribers map[uint64]syncSubscriber
}

// NewSyncBroker constructs an in-memory SSE broker.
func NewSyncBroker() *SyncBroker {
	return &SyncBroker{
		subscribers: make(map[uint64]syncSubscriber),
	}
}

// Subscribe registers a listener for userID/scope and returns an event channel plus an unsubscribe func.
func (b *SyncBroker) Subscribe(userID string, scope models.AccountScope) (<-chan SyncEvent, func()) {
	if scope == "" {
		scope = models.AccountScopeHousehold
	}
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	ch := make(chan SyncEvent, 8)
	b.subscribers[id] = syncSubscriber{userID: userID, scope: scope, ch: ch}
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			if sub, ok := b.subscribers[id]; ok {
				delete(b.subscribers, id)
				close(sub.ch)
			}
			b.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

// Publish notifies connected subscribers that have visibility into event's project scope.
// Never blocks on slow consumers: a full buffer is skipped because the client's next pull catches up.
func (b *SyncBroker) Publish(event SyncEvent) {
	if b == nil {
		return
	}
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, sub := range b.subscribers {
		allowed := sub.userID == event.OwnerUserID
		if !allowed && len(event.MemberUserIDs) > 0 {
			for _, mid := range event.MemberUserIDs {
				if mid == sub.userID {
					allowed = true
					break
				}
			}
		}
		if !allowed && len(event.MemberUserIDs) == 0 && event.Visibility == models.ProjectVisibilityShared && sub.scope == models.AccountScopeHousehold {
			allowed = true
		}
		if !allowed {
			continue
		}
		select {
		case sub.ch <- event:
		default:
		}
	}
}
