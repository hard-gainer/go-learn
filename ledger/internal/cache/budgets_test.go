package cache

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"ledger/internal/domain"
	"ledger/internal/service"
	"ledger/testutil"

	"github.com/redis/go-redis/v9"
)

func TestBudgetListCache(t *testing.T) {
	client := openTestRedis(t)
	base := testutil.NewService(t, "../../migrations")
	cached := WithBudgetLists(base, client)
	owner := budgetTestContext(t, client)
	other := budgetTestContext(t, client)
	key := budgetListKey(owner)
	food := domain.Budget{Category: "food", Limit: 100}
	setTestBudget(t, owner, cached, food)
	checkBudgetList(t, owner, cached, []domain.Budget{food})
	if ttl, err := client.client.PTTL(owner, key).Result(); err != nil || ttl < 10*time.Second || ttl > budgetListTTL {
		t.Fatalf("budget list TTL = %v, error = %v", ttl, err)
	}

	updated := domain.Budget{Category: "food", Limit: 200}
	setTestBudget(t, owner, base, updated)
	checkBudgetList(t, owner, cached, []domain.Budget{food})
	checkBudgetList(t, other, cached, []domain.Budget{})

	setTestBudget(t, owner, cached, updated)
	if _, err := client.client.Get(owner, key).Result(); !errors.Is(err, redis.Nil) {
		t.Fatalf("budget cache after SetBudget: %v, want missing key", err)
	}
	if result, err := client.client.Get(other, budgetListKey(other)).Result(); err != nil || result != "[]" {
		t.Fatalf("other owner's cached list = %q, error = %v", result, err)
	}
	checkBudgetList(t, owner, cached, []domain.Budget{updated})

	disconnected := openTestRedis(t)
	if err := disconnected.Close(); err != nil {
		t.Fatal(err)
	}
	fallback := WithBudgetLists(base, disconnected)
	setTestBudget(t, owner, fallback, food)
	checkBudgetList(t, owner, fallback, []domain.Budget{food})
}

func TestBudgetListCacheRejectsConcurrentStaleFill(t *testing.T) {
	client := openTestRedis(t)
	base := testutil.NewService(t, "../../migrations")
	owner := budgetTestContext(t, client)
	food := domain.Budget{Category: "food", Limit: 100}
	setTestBudget(t, owner, base, food)

	reader := blockingBudgetList{Service: base, read: make(chan struct{}), resume: make(chan struct{})}
	cachedReader := WithBudgetLists(reader, client)
	cachedWriter := WithBudgetLists(base, client)
	result := make(chan error, 1)
	go func() {
		_, err := cachedReader.ListBudgets(owner)
		result <- err
	}()
	defer close(reader.resume)
	select {
	case <-reader.read:
	case <-time.After(2 * time.Second):
		t.Fatal("list did not reach PostgreSQL")
	}

	updated := domain.Budget{Category: "food", Limit: 200}
	setTestBudget(t, owner, cachedWriter, updated)
	reader.resume <- struct{}{}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	checkBudgetList(t, owner, cachedWriter, []domain.Budget{updated})
}

type blockingBudgetList struct {
	service.Service
	read   chan struct{}
	resume chan struct{}
}

func (s blockingBudgetList) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	budgets, err := s.Service.ListBudgets(ctx)
	close(s.read)
	<-s.resume
	return budgets, err
}

func openTestRedis(t *testing.T) *Redis {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run Redis integration tests")
	}
	t.Setenv("REDIS_ADDR", addr)
	client, err := Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func budgetTestContext(t *testing.T, client *Redis) context.Context {
	t.Helper()
	var id [16]byte
	rand.Read(id[:])
	ctx := domain.WithOwner(t.Context(), fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]))
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = client.client.Del(cleanup, budgetListKey(ctx)).Err()
	})
	return ctx
}

func setTestBudget(t *testing.T, ctx context.Context, svc service.Service, budget domain.Budget) {
	t.Helper()
	if err := svc.SetBudget(ctx, budget); err != nil {
		t.Fatal(err)
	}
}

func checkBudgetList(t *testing.T, ctx context.Context, svc service.Service, want []domain.Budget) {
	t.Helper()
	got, err := svc.ListBudgets(ctx)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("ListBudgets = %v, error = %v, want %v", got, err, want)
	}
}
