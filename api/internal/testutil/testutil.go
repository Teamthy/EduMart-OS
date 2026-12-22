// Package testutil starts the real dependencies integration tests run against.
package testutil

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Postgres starts a throwaway PostgreSQL and returns its URL. Setting EDUMART_TEST_DATABASE_URL
// uses an existing, empty database instead. If neither is possible the test fails: a suite
// that skips its database tests would pass while proving nothing.
func Postgres(t *testing.T) string {
	t.Helper()
	if url := os.Getenv("EDUMART_TEST_DATABASE_URL"); url != "" {
		return url
	}
	ctx := context.Background()
	c, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("edumart_test"),
		tcpostgres.WithUsername("edumart"),
		tcpostgres.WithPassword("edumart"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(90*time.Second)),
	)
	if err != nil {
		t.Fatalf("start postgres container (is Docker running? or set EDUMART_TEST_DATABASE_URL): %v", err)
	}
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string: %v", err)
	}
	return url
}

// Redis starts a throwaway Redis and returns its URL, or uses EDUMART_TEST_REDIS_URL.
func Redis(t *testing.T) string {
	t.Helper()
	if url := os.Getenv("EDUMART_TEST_REDIS_URL"); url != "" {
		return url
	}
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "redis:7-alpine",
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForLog("Ready to accept connections").WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start redis container (is Docker running? or set EDUMART_TEST_REDIS_URL): %v", err)
	}
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	endpoint, err := c.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("redis endpoint: %v", err)
	}
	return "redis://" + endpoint
}
