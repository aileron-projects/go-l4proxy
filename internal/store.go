package internal

import (
	"errors"
	"sync"
)

// ComparableCloser is a comparable type that has a Close method.
type ComparableCloser interface {
	comparable
	Close() error
}

// CloserStore stores [ComparableCloser].
// All methods are safe for concurrent use.
type CloserStore[T ComparableCloser] struct {
	mu      sync.Mutex
	closers map[T]struct{}
}

// CloseAll calls the Close method of all stored closers
// and removes them from the store.
func (m *CloserStore[T]) CloseAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var errs []error
	for closer := range m.closers {
		delete(m.closers, closer)
		if err := closer.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Store adds the given closer to the store.
// If the same closer already exists, it is replaced.
func (m *CloserStore[T]) Store(closer T) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closers == nil {
		m.closers = map[T]struct{}{}
	}
	m.closers[closer] = struct{}{}
}

// Delete deletes the closer from the store.
func (m *CloserStore[T]) Delete(closer T) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.closers, closer)
}

// Length returns the number of closers.
func (m *CloserStore[T]) Length() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.closers)
}
