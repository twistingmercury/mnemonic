package graph_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
	neo4jcfg "github.com/neo4j/neo4j-go-driver/v5/neo4j/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/twistingmercury/mnemonic/internal/enricher/metrics"
	"github.com/twistingmercury/mnemonic/internal/enricher/repository/graph"
)

// Invalid input is rejected before the driver is touched, so a nil driver is fine.
func TestSyncPattern_RejectsInvalidPattern(t *testing.T) {
	repo := graph.NewRepository(nil, "neo4j", nil)
	ctx := context.Background()

	err := repo.SyncPattern(ctx, graph.Pattern{Name: "p"}, nil, 0.3)
	assert.ErrorContains(t, err, "pattern ID must not be nil UUID")

	err = repo.SyncPattern(ctx, graph.Pattern{ID: uuid.New(), Name: "  "}, nil, 0.3)
	assert.ErrorContains(t, err, "pattern name must not be empty")
}

func TestDeletePattern_RejectsNilID(t *testing.T) {
	repo := graph.NewRepository(nil, "neo4j", nil)

	err := repo.DeletePattern(context.Background(), uuid.Nil)

	assert.ErrorContains(t, err, "pattern ID must not be nil UUID")
}

func syncOnePattern(ctx context.Context, repo graph.Repository) error {
	pattern := graph.Pattern{ID: uuid.New(), Name: "p"}
	concepts := []graph.Concept{{Name: "go", Type: "technology"}}
	return repo.SyncPattern(ctx, pattern, concepts, 0.3)
}

func deleteOnePattern(ctx context.Context, repo graph.Repository) error {
	patternID := uuid.New()
	return repo.DeletePattern(ctx, patternID)
}

// TestRepository_Instruments verifies that a failed operation produces an
// errored client span and is counted in the database metrics.
//
// The operations share one test because the package tracer binds to the first
// global tracer provider and ignores later ones.
func TestRepository_Instruments(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	// Nothing listens on port 1, so the transaction fails fast without retries.
	driver, err := neo4j.NewDriverWithContext("bolt://127.0.0.1:1", neo4j.NoAuth(), disableRetries)
	require.NoError(t, err)
	t.Cleanup(func() { _ = driver.Close(context.Background()) })

	cases := []struct {
		spanName string
		run      func(ctx context.Context, repo graph.Repository) error
	}{
		{spanName: "neo4j SyncPattern", run: syncOnePattern},
		{spanName: "neo4j DeletePattern", run: deleteOnePattern},
	}

	for _, tc := range cases {
		t.Run(tc.spanName, func(t *testing.T) {
			reader := sdkmetric.NewManualReader()
			meterProvider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
			meter := meterProvider.Meter("test")
			dbMetrics, err := metrics.NewDatabase(meter)
			require.NoError(t, err)
			repo := graph.NewRepository(driver, "neo4j", dbMetrics)

			err = tc.run(context.Background(), repo)
			require.Error(t, err)

			assertErroredSpan(t, recorder, tc.spanName)
			assertFailureMetrics(t, reader)
		})
	}
}

func disableRetries(c *neo4jcfg.Config) {
	c.MaxTransactionRetryTime = 0
}

func assertErroredSpan(t *testing.T, recorder *tracetest.SpanRecorder, name string) {
	t.Helper()

	var span sdktrace.ReadOnlySpan
	for _, s := range recorder.Ended() {
		if s.Name() == name {
			span = s
		}
	}
	require.NotNil(t, span, "expected a %s span", name)
	status := span.Status()
	assert.Equal(t, codes.Error, status.Code)
}

func assertFailureMetrics(t *testing.T, reader *sdkmetric.ManualReader) {
	t.Helper()

	var data metricdata.ResourceMetrics
	err := reader.Collect(context.Background(), &data)
	require.NoError(t, err)

	names := map[string]bool{}
	for _, sm := range data.ScopeMetrics {
		for _, m := range sm.Metrics {
			names[m.Name] = true
		}
	}
	assert.True(t, names["mnemonic.db.query_latency"], "latency should be recorded")
	assert.True(t, names["mnemonic.db.query_errors"], "error should be counted")
}
