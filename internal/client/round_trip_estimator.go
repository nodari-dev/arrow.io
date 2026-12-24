package client

import "time"

const (
	maximumSentInputRecordCount = 90
	previousRoundTripWeight     = 0.9
)

type sentInputRecord struct {
	sequenceNumber uint32
	sentAt         time.Time
}

// RoundTripEstimator smooths the time between sending an input and seeing it acknowledged.
type RoundTripEstimator struct {
	sentInputRecords              []sentInputRecord
	smoothedRoundTripMilliseconds float64
	hasSample                     bool
}

// NewRoundTripEstimator returns an estimator with no samples.
func NewRoundTripEstimator() *RoundTripEstimator {
	return &RoundTripEstimator{}
}

// RecordInputSent remembers when an input was sent, keeping at most 90 entries.
func (roundTripEstimator *RoundTripEstimator) RecordInputSent(sequenceNumber uint32, sentAt time.Time) {
	roundTripEstimator.sentInputRecords = append(roundTripEstimator.sentInputRecords, sentInputRecord{sequenceNumber, sentAt})
	if overflowCount := len(roundTripEstimator.sentInputRecords) - maximumSentInputRecordCount; overflowCount > 0 {
		roundTripEstimator.sentInputRecords = append(roundTripEstimator.sentInputRecords[:0], roundTripEstimator.sentInputRecords[overflowCount:]...)
	}
}

// RecordInputAcknowledged samples the round trip of the acknowledged input and smooths it.
func (roundTripEstimator *RoundTripEstimator) RecordInputAcknowledged(lastAppliedInputSequenceNumber uint32, acknowledgedAt time.Time) {
	acknowledgedIndex := -1
	for index, sentRecord := range roundTripEstimator.sentInputRecords {
		if sentRecord.sequenceNumber == lastAppliedInputSequenceNumber {
			acknowledgedIndex = index
			break
		}
	}
	if acknowledgedIndex < 0 {
		return
	}
	sampleMilliseconds := float64(acknowledgedAt.Sub(roundTripEstimator.sentInputRecords[acknowledgedIndex].sentAt)) / float64(time.Millisecond)
	roundTripEstimator.sentInputRecords = append(roundTripEstimator.sentInputRecords[:0], roundTripEstimator.sentInputRecords[acknowledgedIndex+1:]...)
	if !roundTripEstimator.hasSample {
		roundTripEstimator.smoothedRoundTripMilliseconds = sampleMilliseconds
		roundTripEstimator.hasSample = true
		return
	}
	roundTripEstimator.smoothedRoundTripMilliseconds = previousRoundTripWeight*roundTripEstimator.smoothedRoundTripMilliseconds + (1-previousRoundTripWeight)*sampleMilliseconds
}

// RoundTripMilliseconds is the smoothed round trip; hasSample is false before the first acknowledgement.
func (roundTripEstimator *RoundTripEstimator) RoundTripMilliseconds() (roundTripMilliseconds float64, hasSample bool) {
	return roundTripEstimator.smoothedRoundTripMilliseconds, roundTripEstimator.hasSample
}
