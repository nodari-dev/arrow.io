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

func NewRoundTripEstimator() *RoundTripEstimator {
	return &RoundTripEstimator{}
}

func (roundTripEstimator *RoundTripEstimator) RecordInputSent(sequenceNumber uint32, sentAt time.Time) {
	roundTripEstimator.sentInputRecords = append(roundTripEstimator.sentInputRecords, sentInputRecord{sequenceNumber, sentAt})
	if overflowCount := len(roundTripEstimator.sentInputRecords) - maximumSentInputRecordCount; overflowCount > 0 {
		roundTripEstimator.sentInputRecords = append(roundTripEstimator.sentInputRecords[:0], roundTripEstimator.sentInputRecords[overflowCount:]...)
	}
}

func (roundTripEstimator *RoundTripEstimator) RecordInputAcknowledged(lastAppliedInputSequenceNumber uint32, acknowledgedAt time.Time) {
	acknowledgedIndex := -1
	for index, record := range roundTripEstimator.sentInputRecords {
		if record.sequenceNumber == lastAppliedInputSequenceNumber {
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

func (roundTripEstimator *RoundTripEstimator) RoundTripMilliseconds() (roundTripMilliseconds float64, hasSample bool) {
	return roundTripEstimator.smoothedRoundTripMilliseconds, roundTripEstimator.hasSample
}
