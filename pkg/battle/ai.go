package battle

// PlanEnemyCommand chooses a deterministic command for the living troop member at troopIndex using its AI action list, Runner.Database skill definitions, and Runner.RNG. When no AI action is eligible or affordable, it falls back to a basic attack against a random living party member. It returns false when the battle has ended, troopIndex is invalid/defeated, or no valid target exists.
func (r *Runner) PlanEnemyCommand(troopIndex int) (Command, bool) {
	if r.Done() {
		return Command{}, false
	}
	ref := Ref{Side: TroopSide, Index: troopIndex}
	actor := r.fighter(ref)
	if actor == nil || !actor.Alive {
		return Command{}, false
	}

	turn := r.Turn + 1
	hpRatio := 1.0
	if maxHP := actor.effectiveMaxHP(); maxHP > 0 {
		hpRatio = clamp01(float64(actor.HP) / float64(maxHP))
	}

	type candidate struct {
		action Action
		weight int
	}
	var pool []candidate
	totalWeight := 0

	for _, ea := range actor.AI {
		if ea.Weight <= 0 || !ea.Condition.Matches(turn, hpRatio, actor.HasState) {
			continue
		}
		act := r.resolveAISkillAction(ea.Skill)
		if !canAffordCosts(actor, act) {
			continue
		}
		if !r.hasTargetForScope(TroopSide, act.Scope) {
			continue
		}
		pool = append(pool, candidate{action: act, weight: ea.Weight})
		totalWeight += ea.Weight
	}

	chosen := Action{ID: "attack", Scope: OneEnemy}
	if totalWeight > 0 {
		roll := r.RNG.Intn(totalWeight)
		acc := 0
		for _, c := range pool {
			acc += c.weight
			if roll < acc {
				chosen = c.action
				break
			}
		}
	}

	target, ok := r.pickTargetForScope(TroopSide, chosen.Scope)
	if !ok {
		return Command{}, false
	}
	return Command{Actor: ref, Action: chosen, Target: target}, true
}

func (r *Runner) resolveAISkillAction(skillID string) Action {
	if r.Database != nil {
		if sk := r.Database.Skill(skillID); sk != nil {
			return ActionFromSkill(*sk)
		}
	}
	return Action{ID: skillID, Scope: OneEnemy}
}

func (r *Runner) hasTargetForScope(actorSide Side, scope Scope) bool {
	switch scope {
	case "", OneEnemy, AllEnemies, RandomEnemies:
		return len(r.livingIndices(actorSide.opponent())) > 0
	case OneAlly:
		return len(r.livingIndices(actorSide)) > 0
	case OneDeadAlly, AllDeadAllies:
		return len(r.deadIndices(actorSide)) > 0
	case Self, AllAllies:
		return true
	default:
		return false
	}
}

func (r *Runner) pickTargetForScope(actorSide Side, scope Scope) (int, bool) {
	switch scope {
	case "", OneEnemy:
		living := r.livingIndices(actorSide.opponent())
		if len(living) == 0 {
			return 0, false
		}
		return living[r.RNG.Intn(len(living))], true
	case OneAlly:
		living := r.livingIndices(actorSide)
		if len(living) == 0 {
			return 0, false
		}
		return living[r.RNG.Intn(len(living))], true
	case OneDeadAlly:
		dead := r.deadIndices(actorSide)
		if len(dead) == 0 {
			return 0, false
		}
		return dead[r.RNG.Intn(len(dead))], true
	case AllEnemies, RandomEnemies:
		return 0, len(r.livingIndices(actorSide.opponent())) > 0
	case AllDeadAllies:
		return 0, len(r.deadIndices(actorSide)) > 0
	case Self, AllAllies:
		return 0, true
	default:
		return 0, false
	}
}

func (r *Runner) deadIndices(side Side) []int {
	var out []int
	for i, f := range r.side(side) {
		if !f.Alive {
			out = append(out, i)
		}
	}
	return out
}

// PlanTroopCommands plans deterministic AI commands for every living troop member in index order.
func (r *Runner) PlanTroopCommands() []Command {
	if r.Done() {
		return nil
	}
	var cmds []Command
	for i := range r.Troop {
		if !r.Troop[i].Alive {
			continue
		}
		if cmd, ok := r.PlanEnemyCommand(i); ok {
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}

// ResolveParty executes partyCommands while automatically planning AI commands for living troop members that do not already have a command in partyCommands. In ModeGauge it acts for ready fighters.
func (r *Runner) ResolveParty(partyCommands []Command) []Event {
	if r.Done() {
		return nil
	}
	if r.Rules.effectiveTurnMode() == ModeGauge {
		supplied := make(map[Ref]Command, len(partyCommands))
		for _, c := range partyCommands {
			supplied[c.Actor] = c
		}
		var events []Event
		for _, ref := range r.Ready() {
			if cmd, ok := supplied[ref]; ok {
				events = append(events, r.Act(cmd)...)
			} else if ref.Side == TroopSide {
				if cmd, ok := r.PlanEnemyCommand(ref.Index); ok {
					events = append(events, r.Act(cmd)...)
				}
			}
			if r.Done() {
				return events
			}
		}
		return events
	}

	hasTroopCmd := make(map[int]bool)
	all := make([]Command, 0, len(partyCommands)+len(r.Troop))
	for _, c := range partyCommands {
		all = append(all, c)
		if c.Actor.Side == TroopSide {
			hasTroopCmd[c.Actor.Index] = true
		}
	}
	for i := range r.Troop {
		if hasTroopCmd[i] || !r.Troop[i].Alive {
			continue
		}
		if tc, ok := r.PlanEnemyCommand(i); ok {
			all = append(all, tc)
		}
	}
	return r.Resolve(all)
}
