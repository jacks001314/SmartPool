package quota

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	ErrRateLimited    = errors.New("rpm limit exceeded")
	ErrConcurrency    = errors.New("concurrency limit exceeded")
	ErrBudgetExceeded = errors.New("budget exhausted")
	ErrUnavailable    = errors.New("quota backend unavailable")
)

type RequestLimit struct {
	TenantID         string
	AccessKeyID      string
	RequestID        string
	Month            string
	RPMLimit         int
	ConcurrencyLimit int
	MonthlyBudget    *int64
	ReserveMicros    int64
}

type Lease struct {
	TenantID       string
	AccessKeyID    string
	RequestID      string
	Month          string
	ReserveMicros  int64
	HasBudget      bool
	HasConcurrency bool
}

type Limiter interface {
	Acquire(context.Context, RequestLimit) (*Lease, error)
	Release(context.Context, *Lease, int64) error
}

type InMemory struct {
	mu            sync.Mutex
	rpm           map[string]int
	concurrency   map[string]int
	budgetUsed    map[string]int64
	budgetReserve map[string]int64
	leases        map[string]Lease
}

func NewInMemory() *InMemory {
	return &InMemory{
		rpm:           map[string]int{},
		concurrency:   map[string]int{},
		budgetUsed:    map[string]int64{},
		budgetReserve: map[string]int64{},
		leases:        map[string]Lease{},
	}
}

func (m *InMemory) Acquire(_ context.Context, request RequestLimit) (*Lease, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	window := time.Now().UTC().Format("2006-01-02T15:04")
	rpmKey := request.AccessKeyID + "|" + window
	if request.RPMLimit > 0 && m.rpm[rpmKey] >= request.RPMLimit {
		return nil, ErrRateLimited
	}
	if request.ConcurrencyLimit > 0 && m.concurrency[request.AccessKeyID] >= request.ConcurrencyLimit {
		return nil, ErrConcurrency
	}
	hasBudget := request.MonthlyBudget != nil
	if hasBudget {
		if m.budgetUsed[request.Month+"|"+request.AccessKeyID]+m.budgetReserve[request.Month+"|"+request.AccessKeyID]+request.ReserveMicros > *request.MonthlyBudget {
			return nil, ErrBudgetExceeded
		}
	}
	m.rpm[rpmKey]++
	if request.ConcurrencyLimit > 0 {
		m.concurrency[request.AccessKeyID]++
	}
	if hasBudget {
		m.budgetReserve[request.Month+"|"+request.AccessKeyID] += request.ReserveMicros
	}
	lease := Lease{
		TenantID:       request.TenantID,
		AccessKeyID:    request.AccessKeyID,
		RequestID:      request.RequestID,
		Month:          request.Month,
		ReserveMicros:  request.ReserveMicros,
		HasBudget:      hasBudget,
		HasConcurrency: request.ConcurrencyLimit > 0,
	}
	m.leases[request.RequestID] = lease
	return &lease, nil
}

func (m *InMemory) Release(_ context.Context, lease *Lease, actualMicros int64) error {
	if lease == nil || lease.RequestID == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.leases[lease.RequestID]; !ok {
		return nil
	}
	delete(m.leases, lease.RequestID)
	if lease.HasConcurrency {
		if m.concurrency[lease.AccessKeyID] > 0 {
			m.concurrency[lease.AccessKeyID]--
		}
	}
	if lease.HasBudget {
		key := lease.Month + "|" + lease.AccessKeyID
		m.budgetReserve[key] -= lease.ReserveMicros
		if m.budgetReserve[key] < 0 {
			m.budgetReserve[key] = 0
		}
		if actualMicros < 0 {
			actualMicros = 0
		}
		m.budgetUsed[key] += actualMicros
	}
	return nil
}

func MonthKey(at time.Time) string {
	return at.UTC().Format("2006-01")
}
