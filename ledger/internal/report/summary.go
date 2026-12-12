package report

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"ledger/internal/cache"
	"ledger/internal/domain"
)

const summaryTTL = 30 * time.Second

type expenseSummarizer interface {
	GetReportSummary(ctx context.Context, from, to time.Time) ([]domain.CategoryTotal, error)
}

type Service struct {
	store expenseSummarizer
	redis *cache.Redis
}

func New(store expenseSummarizer, redis *cache.Redis) *Service {
	return &Service{store: store, redis: redis}
}

func (s *Service) GetReportSummary(ctx context.Context, from, to time.Time) ([]domain.CategoryTotal, error) {
	summary, _, err := s.getSummary(ctx, from, to)
	return summary, err
}

func (s *Service) getSummary(ctx context.Context, from, to time.Time) ([]domain.CategoryTotal, string, error) {
	if err := domain.ValidateReportRange(from, to); err != nil {
		return nil, "", err
	}

	if s.redis == nil {
		summary, err := s.store.GetReportSummary(ctx, from, to)
		return summary, "BYPASS", err
	}
	start, end := from.Format(time.DateOnly), to.Format(time.DateOnly)
	key := "report:summary:" + start + ":" + end
	if data, err := s.redis.Get(ctx, key); err != nil {
		log.Printf("read report cache: %v", err)
	} else if data != nil {
		var cached []domain.CategoryTotal
		if err := json.Unmarshal(data, &cached); err != nil {
			log.Printf("decode report cache: %v", err)
		} else if cached != nil {
			return cached, "HIT", nil
		}
	}

	summary, err := s.store.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, "", err
	}
	data, err := json.Marshal(summary)
	if err != nil {
		log.Printf("encode report cache: %v", err)
	} else if err := s.redis.Set(ctx, key, data, summaryTTL); err != nil {
		log.Printf("write report cache: %v", err)
	} else {
		return summary, "MISS", nil
	}
	return summary, "BYPASS", nil
}
