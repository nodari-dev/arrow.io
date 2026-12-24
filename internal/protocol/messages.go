// Package protocol holds the binary wire format shared by server and client.
// All multi-byte values are little-endian and the first byte is the message type.
package protocol

import (
	"errors"
	"math"

	"arrowio/internal/simulation"
)

const (
	MessageTypeInput    = 1
	MessageTypeWelcome  = 2
	MessageTypeRejected = 3
	MessageTypeSnapshot = 4

	RejectedReasonFull = 1
)

const (
	inputMessageByteCount             = 11
	snapshotHeaderByteCount           = 8
	snapshotPlayerByteCount           = 19
	snapshotArrowCountByteCount       = 2
	snapshotArrowByteCount            = 21
	maximumPhaseRemainingMilliseconds = math.MaxUint16
)

var (
	ErrMessageTruncated   = errors.New("protocol: message truncated")
	ErrUnknownMessageType = errors.New("protocol: unknown message type")
	ErrNonFiniteAimAngle  = errors.New("protocol: aim angle is not finite")
	ErrTrailingBytes      = errors.New("protocol: trailing bytes after message")
	ErrInvalidPlayerSlot  = errors.New("protocol: player slot out of range")
)

// ServerMessage is any message the server sends to a client.
type ServerMessage interface{ isServerMessage() }

type WelcomeMessage struct {
	PlayerSlot         uint8
	TickCountPerSecond uint8
}

type RejectedMessage struct {
	Reason uint8
}

type SnapshotMessage struct {
	TickNumber                 uint32
	Phase                      simulation.Phase
	PhaseRemainingMilliseconds uint16
	Players                    [simulation.PlayerSlotCount]SnapshotPlayer
	Arrows                     []SnapshotArrow
}

type SnapshotPlayer struct {
	IsPresent                      bool
	Position                       simulation.Vector
	AimAngleRadians                float32
	HealthPointCount               uint8
	RoundWinCount                  uint8
	LastAppliedInputSequenceNumber uint32
}

type SnapshotArrow struct {
	ArrowID   uint32
	OwnerSlot uint8
	Position  simulation.Vector
	Velocity  simulation.Vector
}

func (WelcomeMessage) isServerMessage()  {}
func (RejectedMessage) isServerMessage() {}
func (SnapshotMessage) isServerMessage() {}

// NewSnapshotMessage builds the wire view of a match state. Phase time is
// converted to milliseconds and clamped to what a uint16 holds.
func NewSnapshotMessage(matchState simulation.MatchState, lastAppliedInputSequenceNumbersBySlot [simulation.PlayerSlotCount]uint32) SnapshotMessage {
	snapshotMessage := SnapshotMessage{
		TickNumber:                 matchState.TickNumber,
		Phase:                      matchState.Phase,
		PhaseRemainingMilliseconds: uint16(min(max(simulation.MillisecondsFromTickCount(matchState.PhaseRemainingTickCount), 0), maximumPhaseRemainingMilliseconds)),
	}
	for slot, playerState := range matchState.Players {
		snapshotMessage.Players[slot] = SnapshotPlayer{
			IsPresent:                      playerState.IsPresent,
			Position:                       playerState.Position,
			AimAngleRadians:                playerState.AimAngleRadians,
			HealthPointCount:               playerState.HealthPointCount,
			RoundWinCount:                  playerState.RoundWinCount,
			LastAppliedInputSequenceNumber: lastAppliedInputSequenceNumbersBySlot[slot],
		}
	}
	for _, arrowState := range matchState.Arrows {
		snapshotMessage.Arrows = append(snapshotMessage.Arrows, SnapshotArrow{
			ArrowID:   arrowState.ArrowID,
			OwnerSlot: arrowState.OwnerSlot,
			Position:  arrowState.Position,
			Velocity:  arrowState.Velocity,
		})
	}
	return snapshotMessage
}
