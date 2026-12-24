package client

import (
	"math"
	"testing"
	"time"
)

func TestRoundTripEstimatorFirstSampleIsExact(t *testing.T) {
	roundTripEstimator := NewRoundTripEstimator()
	if _, hasSample := roundTripEstimator.RoundTripMilliseconds(); hasSample {
		t.Fatal("fresh estimator has sample")
	}
	sentAt := time.Unix(1000, 0)
	roundTripEstimator.RecordInputSent(1, sentAt)
	roundTripEstimator.RecordInputAcknowledged(1, sentAt.Add(80*time.Millisecond))
	roundTripMilliseconds, hasSample := roundTripEstimator.RoundTripMilliseconds()
	if !hasSample || math.Abs(roundTripMilliseconds-80) > 0.001 {
		t.Fatalf("got %v, %v; want 80, true", roundTripMilliseconds, hasSample)
	}
}

func TestRoundTripEstimatorSmoothsLaterSamples(t *testing.T) {
	roundTripEstimator := NewRoundTripEstimator()
	sentAt := time.Unix(1000, 0)
	roundTripEstimator.RecordInputSent(1, sentAt)
	roundTripEstimator.RecordInputSent(2, sentAt)
	roundTripEstimator.RecordInputAcknowledged(1, sentAt.Add(80*time.Millisecond))
	roundTripEstimator.RecordInputAcknowledged(2, sentAt.Add(180*time.Millisecond))
	roundTripMilliseconds, _ := roundTripEstimator.RoundTripMilliseconds()
	if math.Abs(roundTripMilliseconds-90) > 0.001 {
		t.Fatalf("got %v, want 90", roundTripMilliseconds)
	}
}

func TestRoundTripEstimatorIgnoresRepeatedAcknowledgement(t *testing.T) {
	roundTripEstimator := NewRoundTripEstimator()
	sentAt := time.Unix(1000, 0)
	roundTripEstimator.RecordInputSent(1, sentAt)
	roundTripEstimator.RecordInputAcknowledged(1, sentAt.Add(80*time.Millisecond))
	roundTripEstimator.RecordInputAcknowledged(1, sentAt.Add(500*time.Millisecond))
	roundTripMilliseconds, _ := roundTripEstimator.RoundTripMilliseconds()
	if math.Abs(roundTripMilliseconds-80) > 0.001 {
		t.Fatalf("got %v, want 80", roundTripMilliseconds)
	}
}

func TestRoundTripEstimatorKeepsAtMostNinetyEntries(t *testing.T) {
	roundTripEstimator := NewRoundTripEstimator()
	sentAt := time.Unix(1000, 0)
	for sequenceNumber := uint32(1); sequenceNumber <= 100; sequenceNumber++ {
		roundTripEstimator.RecordInputSent(sequenceNumber, sentAt)
	}
	roundTripEstimator.RecordInputAcknowledged(5, sentAt.Add(time.Second))
	if _, hasSample := roundTripEstimator.RoundTripMilliseconds(); hasSample {
		t.Fatal("sequence 5 should have been evicted")
	}
}
