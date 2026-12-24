package simulation

import "slices"

// StepMatch advances the match one tick and returns the new state.
func StepMatch(matchState MatchState, playerInputsBySlot [PlayerSlotCount][]PlayerInput) MatchState {
	matchState.Arrows = slices.Clone(matchState.Arrows)
	matchState.TickNumber++
	matchState = advancePhaseTimer(matchState)

	if IsMovementAllowed(matchState.Phase) {
		for slot := range matchState.Players {
			if matchState.Players[slot].IsPresent {
				matchState = applyPlayerInputs(matchState, uint8(slot), playerInputsBySlot[slot])
			}
		}
	}

	for slot := range matchState.Players {
		playerState := &matchState.Players[slot]
		if playerState.FireCooldownRemainingTickCount > 0 {
			playerState.FireCooldownRemainingTickCount--
		}
	}

	if matchState.Phase == PhaseRound {
		matchState = advanceRound(matchState)
	}
	return matchState
}

// advancePhaseTimer counts down timed phases and performs the transition at zero.
func advancePhaseTimer(matchState MatchState) MatchState {
	switch matchState.Phase {
	case PhaseCountdown, PhaseRoundOver, PhaseMatchOver:
	default:
		return matchState
	}
	matchState.PhaseRemainingTickCount--
	if matchState.PhaseRemainingTickCount > 0 {
		return matchState
	}
	switch matchState.Phase {
	case PhaseCountdown:
		matchState.Phase = PhaseRound
		matchState.PhaseRemainingTickCount = 0
	case PhaseRoundOver:
		matchState = startCountdown(matchState)
	case PhaseMatchOver:
		for slot := range matchState.Players {
			matchState.Players[slot].RoundWinCount = 0
		}
		matchState.LastRoundWinnerSlot = -1
		matchState.MatchWinnerSlot = -1
		matchState = startCountdown(matchState)
	}
	return matchState
}

// applyPlayerInputs applies every queued input of one player in order.
func applyPlayerInputs(matchState MatchState, playerSlot uint8, playerInputs []PlayerInput) MatchState {
	playerState := &matchState.Players[playerSlot]
	for _, playerInput := range playerInputs {
		playerState.Position = MovePlayer(playerState.Position, playerInput.MovementFlags)
		playerState.AimAngleRadians = playerInput.AimAngleRadians
		if matchState.Phase == PhaseRound && playerInput.IsFireHeld && playerState.FireCooldownRemainingTickCount == 0 {
			matchState.Arrows = append(matchState.Arrows,
				NewArrow(matchState.NextArrowID, playerSlot, playerState.Position, playerState.AimAngleRadians))
			matchState.NextArrowID++
			playerState.FireCooldownRemainingTickCount = TickCountFromMilliseconds(ArrowCooldownMilliseconds)
		}
	}
	return matchState
}

// advanceRound flies arrows, applies damage and ends the round when a player reaches zero health.
func advanceRound(matchState MatchState) MatchState {
	var playerPositions [PlayerSlotCount]Vector
	var isPlayerPresentBySlot [PlayerSlotCount]bool
	for slot, playerState := range matchState.Players {
		playerPositions[slot] = playerState.Position
		isPlayerPresentBySlot[slot] = playerState.IsPresent
	}
	advanceArrowsResult := AdvanceArrows(matchState.Arrows, playerPositions, isPlayerPresentBySlot)
	matchState.Arrows = advanceArrowsResult.RemainingArrows

	var isDefeatedBySlot [PlayerSlotCount]bool
	for slot := range matchState.Players {
		playerState := &matchState.Players[slot]
		damageHealthPointCount := advanceArrowsResult.HitCountBySlot[slot] * ArrowDamageHealthPointCount
		if damageHealthPointCount >= int(playerState.HealthPointCount) {
			playerState.HealthPointCount = 0
		} else {
			playerState.HealthPointCount -= uint8(damageHealthPointCount)
		}
		isDefeatedBySlot[slot] = playerState.HealthPointCount == 0
	}

	switch {
	case isDefeatedBySlot[0] && isDefeatedBySlot[1]:
		matchState.LastRoundWinnerSlot = -1
	case isDefeatedBySlot[0]:
		matchState = awardRound(matchState, 1)
	case isDefeatedBySlot[1]:
		matchState = awardRound(matchState, 0)
	default:
		return matchState
	}
	matchState.Arrows = nil
	matchState.Phase = PhaseRoundOver
	matchState.PhaseRemainingTickCount = TickCountFromMilliseconds(RoundOverDurationMilliseconds)
	if matchState.MatchWinnerSlot >= 0 {
		matchState.Phase = PhaseMatchOver
		matchState.PhaseRemainingTickCount = TickCountFromMilliseconds(MatchOverDurationMilliseconds)
	}
	return matchState
}

// awardRound credits a round win and records the match winner on the third.
func awardRound(matchState MatchState, winnerSlot int) MatchState {
	matchState.LastRoundWinnerSlot = winnerSlot
	matchState.Players[winnerSlot].RoundWinCount++
	if matchState.Players[winnerSlot].RoundWinCount >= RoundWinCountToWinMatch {
		matchState.MatchWinnerSlot = winnerSlot
	}
	return matchState
}
