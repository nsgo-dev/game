package battle

// CheckTroopEvents evaluates Runner.TroopEvents against the current turn, troop HP ratio, and active troop states, and returns a TroopEventTriggered event for each newly matched event. Each matching event fires at most once per turn (and at most once per battle when Once is true), starts its named command list on Runner.FlowCommands when present, and invokes Runner.OnTroopEvent.
//
// Runner.FlowCommands runs one list at a time: while a list is running (including one paused on a say or a choice), a matching event that has a script is left unfired and is checked again on a later call, so it never cancels the running list. When its list cannot be started (for example, an unknown list name), the event is marked as fired and reported as a TroopEventFailed event carrying the error instead of TroopEventTriggered, and OnTroopEvent is not called; when the list starts but its first update fails, a TroopEventFailed event follows the TroopEventTriggered one.
func (r *Runner) CheckTroopEvents() []Event {
	if r.Done() || len(r.TroopEvents) == 0 {
		return nil
	}
	hpRatio := r.troopHPRatio()
	hasState := func(id string) bool {
		for _, f := range r.Troop {
			if f.Alive && f.HasState(id) {
				return true
			}
		}
		return false
	}

	var events []Event
	for _, ev := range r.TroopEvents {
		if ev.Once && r.FiredTroopEvents[ev.ID] {
			continue
		}
		if lastTurn, ok := r.lastTroopEventTurn[ev.ID]; ok && lastTurn == r.Turn {
			continue
		}
		if !ev.Condition.Matches(r.Turn, hpRatio, hasState) {
			continue
		}
		runsScript := r.FlowCommands != nil && ev.Script != ""
		if runsScript && r.FlowCommands.Running() {
			continue
		}
		if ev.Once {
			if r.FiredTroopEvents == nil {
				r.FiredTroopEvents = make(map[string]bool)
			}
			r.FiredTroopEvents[ev.ID] = true
		}
		if r.lastTroopEventTurn == nil {
			r.lastTroopEventTurn = make(map[string]int)
		}
		r.lastTroopEventTurn[ev.ID] = r.Turn
		if runsScript {
			if err := r.FlowCommands.StartList(ev.Script); err != nil {
				events = append(events, Event{Kind: TroopEventFailed, EventID: ev.ID, Script: ev.Script, Error: err.Error()})
				continue
			}
		}
		events = append(events, Event{
			Kind:    TroopEventTriggered,
			EventID: ev.ID,
			Script:  ev.Script,
		})
		if runsScript {
			if _, err := r.FlowCommands.Update(0); err != nil {
				events = append(events, Event{Kind: TroopEventFailed, EventID: ev.ID, Script: ev.Script, Error: err.Error()})
			}
		}
		if r.OnTroopEvent != nil {
			r.OnTroopEvent(ev)
		}
	}
	return events
}

func (r *Runner) troopHPRatio() float64 {
	var totalHP, totalMaxHP int
	for _, f := range r.Troop {
		if f.HP > 0 {
			totalHP += f.HP
		}
		maxHP := f.effectiveMaxHP()
		if maxHP > 0 {
			totalMaxHP += maxHP
		} else if f.HP > 0 {
			totalMaxHP += f.HP
		}
	}
	if totalMaxHP <= 0 {
		if totalHP > 0 {
			return 1
		}
		return 0
	}
	return clamp01(float64(totalHP) / float64(totalMaxHP))
}
