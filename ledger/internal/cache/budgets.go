package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"ledger/internal/domain"
	"ledger/internal/service"

	"github.com/redis/go-redis/v9"
)

const (
	budgetListTTL      = 20 * time.Second
	budgetCacheTimeout = 200 * time.Millisecond
)

type budgetLists struct {
	service.Service
	redis *Redis
}

func WithBudgetLists(base service.Service, redis *Redis) service.Service {
	if redis == nil {
		return base
	}
	return &budgetLists{Service: base, redis: redis}
}

func (s *budgetLists) SetBudget(ctx context.Context, budget domain.Budget) error {
	if err := s.Service.SetBudget(ctx, budget); err != nil {
		return err
	}

	key := budgetListKey(ctx)
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budgetCacheTimeout)
	defer cancel()
	_, err := s.redis.client.TxPipelined(cacheCtx, func(pipe redis.Pipeliner) error {
		// DEL alone would leave a WATCH on a missing key unaffected.
		pipe.Set(cacheCtx, key, "", 0)
		pipe.Del(cacheCtx, key)
		return nil
	})
	if err != nil {
		log.Printf("invalidate budget list cache: %v", err)
	}
	return nil
}

func (s *budgetLists) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	key := budgetListKey(ctx)
	readCtx, cancel := context.WithTimeout(ctx, budgetCacheTimeout)
	raw, err := s.redis.Get(readCtx, key)
	cancel()
	if err != nil {
		log.Printf("read budget list cache: %v", err)
		return s.Service.ListBudgets(ctx)
	}
	var budgets []domain.Budget
	if raw != nil && json.Unmarshal(raw, &budgets) == nil && budgets != nil {
		return budgets, nil
	}

	// The watch is established before loading PostgreSQL so an overlapping
	// SetBudget cannot leave a stale list in Redis.
	cacheCtx, cancel := context.WithTimeout(ctx, budgetCacheTimeout)
	defer cancel()
	var loaded bool
	var loadErr error
	err = s.redis.client.Watch(cacheCtx, func(tx *redis.Tx) error {
		loaded = true
		budgets, loadErr = s.Service.ListBudgets(ctx)
		if loadErr != nil {
			return loadErr
		}
		data, err := json.Marshal(budgets)
		if err != nil {
			return err
		}
		_, err = tx.TxPipelined(cacheCtx, func(pipe redis.Pipeliner) error {
			pipe.Set(cacheCtx, key, data, budgetListTTL)
			return nil
		})
		return err
	}, key)
	if err != nil && loadErr == nil && !errors.Is(err, redis.TxFailedErr) {
		log.Printf("store budget list cache: %v", err)
	}
	if loaded {
		return budgets, loadErr
	}
	return s.Service.ListBudgets(ctx)
}

func budgetListKey(ctx context.Context) string {
	return "budgets:all:" + domain.Owner(ctx)
}
