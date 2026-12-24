package simulation

// Phase is the stage of a match.
type Phase uint8

const (
	PhaseWaiting   Phase = 0
	PhaseCountdown Phase = 1
	PhaseRound     Phase = 2
	PhaseRoundOver Phase = 3
	PhaseMatchOver Phase = 4
)

// IsMovementAllowed reports whether players may move (and aim) in the phase.
func IsMovementAllowed(phase Phase) bool {
	return phase == PhaseWaiting || phase == PhaseRound
}

// PlayerState is one player slot inside a match.
type PlayerState struct {
	IsPresent                      bool
	Position                       Vector
	AimAngleRadians                float32
	HealthPointCount               uint8
	RoundWinCount                  uint8
	FireCooldownRemainingTickCount int
}

// MatchState is the whole simulated match. StepMatch returns new values and
// never mutates the Arrows slice of its input.
type MatchState struct {
	TickNumber              uint32
	Phase                   Phase
	PhaseRemainingTickCount int
	Players                 [PlayerSlotCount]PlayerState
	Arrows                  []ArrowState
	NextArrowID             uint32
	LastRoundWinnerSlot     int // -1 = draw or none
	MatchWinnerSlot         int // -1 = none
}

// NewMatchState returns a waiting match with nobody present.
func NewMatchState() MatchState {
	return MatchState{
		Phase:               PhaseWaiting,
		LastRoundWinnerSlot: -1,
		MatchWinnerSlot:     -1,
	}
}

// AddPlayer seats a player at spawn. A second player starts the countdown.
// A slot that is already present or out of range leaves the state unchanged.
func AddPlayer(matchState MatchState, playerSlot uint8) MatchState {
	if playerSlot >= PlayerSlotCount || matchState.Players[playerSlot].IsPresent {
		return matchState
	}
	matchState.Players[playerSlot] = PlayerState{
		IsPresent:        true,
		Position:         SpawnPositions[playerSlot],
		HealthPointCount: MaximumHealthPointCount,
	}
	if matchState.Players[0].IsPresent && matchState.Players[1].IsPresent {
		return startCountdown(matchState)
	}
	return matchState
}

// RemovePlayer unseats a player and resets the match to waiting. An absent or
// out-of-range slot leaves the state unchanged.
func RemovePlayer(matchState MatchState, playerSlot uint8) MatchState {
	if playerSlot >= PlayerSlotCount || !matchState.Players[playerSlot].IsPresent {
		return matchState
	}
	matchState.Players[playerSlot].IsPresent = false
	for slot := range matchState.Players {
		matchState.Players[slot].RoundWinCount = 0
		matchState.Players[slot].FireCooldownRemainingTickCount = 0
		matchState.Players[slot].HealthPointCount = MaximumHealthPointCount
	}
	matchState.Phase = PhaseWaiting
	matchState.PhaseRemainingTickCount = 0
	matchState.Arrows = nil
	matchState.LastRoundWinnerSlot = -1
	matchState.MatchWinnerSlot = -1
	return matchState
}

// startCountdown puts both players at spawn with full health and no arrows.
func startCountdown(matchState MatchState) MatchState {
	for slot := range matchState.Players {
		playerState := &matchState.Players[slot]
		playerState.Position = SpawnPositions[slot]
		playerState.HealthPointCount = MaximumHealthPointCount
		playerState.FireCooldownRemainingTickCount = 0
	}
	matchState.Phase = PhaseCountdown
	matchState.PhaseRemainingTickCount = TickCountFromMilliseconds(CountdownDurationMilliseconds)
	matchState.Arrows = nil
	return matchState
}
