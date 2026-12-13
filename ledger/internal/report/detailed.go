package report

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"ledger/internal/cache"
	"ledger/internal/domain"
)

type DetailedStore interface {
	ReadReport(ctx context.Context, from, to time.Time) (domain.Report, error)
	ReportRevision(ctx context.Context) (int64, error)
}

type DetailedService struct {
	store DetailedStore
	redis *cache.Redis
	ttl   time.Duration
}

func NewDetailed(store DetailedStore, redis *cache.Redis, ttl time.Duration) *DetailedService {
	return &DetailedService{store: store, redis: redis, ttl: ttl}
}

func (s *DetailedService) Summary(ctx context.Context, from, to time.Time) (domain.Report, string, error) {
	if err := domain.ValidateReportRange(from, to); err != nil {
		return domain.Report{}, "", err
	}
	if s.redis == nil {
		value, err := s.store.ReadReport(ctx, from, to)
		return value, "BYPASS", err
	}

	revision, err := s.store.ReportRevision(ctx)
	if err != nil {
		return domain.Report{}, "", fmt.Errorf("get report revision: %w", err)
	}
	key := fmt.Sprintf("report:details:v1:%s:%d:%s:%s", domain.Owner(ctx), revision, from.Format(time.DateOnly), to.Format(time.DateOnly))
	cacheCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	data, err := s.redis.Get(cacheCtx, key)
	cancel()
	if err != nil {
		log.Printf("read detailed report cache: %v", err)
		value, err := s.store.ReadReport(ctx, from, to)
		return value, "BYPASS", err
	}
	if data != nil {
		var cached domain.Report
		if err := json.Unmarshal(data, &cached); err == nil && cached.Categories != nil {
			return cached, "HIT", nil
		}
	}

	value, err := s.store.ReadReport(ctx, from, to)
	if err != nil {
		return domain.Report{}, "", err
	}
	data, err = json.Marshal(value)
	if err != nil {
		return domain.Report{}, "", fmt.Errorf("encode report: %w", err)
	}
	cacheCtx, cancel = context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if err := s.redis.Set(cacheCtx, key, data, s.ttl); err != nil {
		log.Printf("write detailed report cache: %v", err)
		return value, "BYPASS", nil
	}
	return value, "MISS", nil
}
