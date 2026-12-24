package server

import (
	"math/rand/v2"
	"time"
)

// ConnectionLatencyOptions configures simulated network delay. Latency is the
// round trip; each direction delays half of it.
type ConnectionLatencyOptions struct {
	SimulatedLatencyMilliseconds int
	SimulatedJitterMilliseconds  int
}

// MessageDelayer computes when a message of one direction should be delivered.
// It is not safe for concurrent use.
type MessageDelayer struct {
	connectionLatencyOptions ConnectionLatencyOptions
	randomSource             *rand.Rand
	previousDeliveryTime     time.Time
}

// NewMessageDelayer returns a delayer for one direction of one connection.
func NewMessageDelayer(connectionLatencyOptions ConnectionLatencyOptions, randomSource *rand.Rand) *MessageDelayer {
	return &MessageDelayer{connectionLatencyOptions: connectionLatencyOptions, randomSource: randomSource}
}

// ComputeDeliveryTime returns now plus half the round trip plus jitter, clamped
// to never be before now or before the previous delivery time (keeps order like TCP).
func (messageDelayer *MessageDelayer) ComputeDeliveryTime(now time.Time) time.Time {
	delayMilliseconds := float64(messageDelayer.connectionLatencyOptions.SimulatedLatencyMilliseconds) / 2
	if jitterMilliseconds := messageDelayer.connectionLatencyOptions.SimulatedJitterMilliseconds; jitterMilliseconds > 0 {
		delayMilliseconds += (messageDelayer.randomSource.Float64()*2 - 1) * float64(jitterMilliseconds)
	}
	delayMilliseconds = max(delayMilliseconds, 0)
	deliveryTime := now.Add(time.Duration(delayMilliseconds * float64(time.Millisecond)))
	if deliveryTime.Before(messageDelayer.previousDeliveryTime) {
		deliveryTime = messageDelayer.previousDeliveryTime
	}
	messageDelayer.previousDeliveryTime = deliveryTime
	return deliveryTime
}
