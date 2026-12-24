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
		player := &matchState.Players[slot]
		if player.FireCooldownRemainingTickCount > 0 {
			player.FireCooldownRemainingTickCount--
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
	player := &matchState.Players[playerSlot]
	for _, playerInput := range playerInputs {
		player.Position = MovePlayer(player.Position, playerInput.MovementFlags)
		player.AimAngleRadians = playerInput.AimAngleRadians
		if matchState.Phase == PhaseRound && playerInput.IsFireHeld && player.FireCooldownRemainingTickCount == 0 {
			matchState.Arrows = append(matchState.Arrows,
				NewArrow(matchState.NextArrowID, playerSlot, player.Position, player.AimAngleRadians))
			matchState.NextArrowID++
			player.FireCooldownRemainingTickCount = TickCountFromMilliseconds(ArrowCooldownMilliseconds)
		}
	}
	return matchState
}

// advanceRound flies arrows, applies damage and ends the round when a player reaches zero health.
func advanceRound(matchState MatchState) MatchState {
	var playerPositions [PlayerSlotCount]Vector
	var isPlayerPresentBySlot [PlayerSlotCount]bool
	for slot, player := range matchState.Players {
		playerPositions[slot] = player.Position
		isPlayerPresentBySlot[slot] = player.IsPresent
	}
	flightResult := AdvanceArrows(matchState.Arrows, playerPositions, isPlayerPresentBySlot)
	matchState.Arrows = flightResult.RemainingArrows

	var isDefeatedBySlot [PlayerSlotCount]bool
	for slot := range matchState.Players {
		player := &matchState.Players[slot]
		damageHealthPointCount := flightResult.HitCountBySlot[slot] * ArrowDamageHealthPointCount
		if damageHealthPointCount >= int(player.HealthPointCount) {
			player.HealthPointCount = 0
		} else {
			player.HealthPointCount -= uint8(damageHealthPointCount)
		}
		isDefeatedBySlot[slot] = player.HealthPointCount == 0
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
