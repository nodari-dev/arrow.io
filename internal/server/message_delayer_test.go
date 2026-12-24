package server

import (
	"math/rand/v2"
	"testing"
	"time"
)

func newTestRandomSource() *rand.Rand {
	return rand.New(rand.NewPCG(1, 2))
}

func TestComputeDeliveryTimeWithoutLatencyIsNow(t *testing.T) {
	messageDelayer := NewMessageDelayer(ConnectionLatencyOptions{}, newTestRandomSource())
	now := time.Unix(1000, 0)
	if deliveryTime := messageDelayer.ComputeDeliveryTime(now); !deliveryTime.Equal(now) {
		t.Fatalf("delivery time %v, want %v", deliveryTime, now)
	}
}

func TestComputeDeliveryTimeAddsHalfOfRoundTrip(t *testing.T) {
	messageDelayer := NewMessageDelayer(ConnectionLatencyOptions{SimulatedLatencyMilliseconds: 100}, newTestRandomSource())
	now := time.Unix(1000, 0)
	expectedDeliveryTime := now.Add(50 * time.Millisecond)
	if deliveryTime := messageDelayer.ComputeDeliveryTime(now); !deliveryTime.Equal(expectedDeliveryTime) {
		t.Fatalf("delivery time %v, want %v", deliveryTime, expectedDeliveryTime)
	}
}

func TestComputeDeliveryTimeNeverGoesBackwards(t *testing.T) {
	messageDelayer := NewMessageDelayer(ConnectionLatencyOptions{SimulatedLatencyMilliseconds: 100, SimulatedJitterMilliseconds: 30}, newTestRandomSource())
	now := time.Unix(1000, 0)
	previousDeliveryTime := time.Time{}
	for callIndex := range 1000 {
		deliveryTime := messageDelayer.ComputeDeliveryTime(now)
		if deliveryTime.Before(previousDeliveryTime) {
			t.Fatalf("call %d: delivery time %v before previous %v", callIndex, deliveryTime, previousDeliveryTime)
		}
		if deliveryTime.Before(now) {
			t.Fatalf("call %d: delivery time %v before now", callIndex, deliveryTime)
		}
		previousDeliveryTime = deliveryTime
	}
}
