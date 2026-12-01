package quest

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// SnapshotVersion is the Snapshot schema version this package writes and reads.
const SnapshotVersion = 1

// ErrInvalidSnapshot reports a Snapshot that Restore refuses: a wrong version, an unknown or duplicate quest or objective, progress outside an objective's range, or a combination of states and progress that a Log cannot reach.
var ErrInvalidSnapshot = errors.New("quest: invalid snapshot")

// Snapshot is a Log's progress as plain data that encodes to stable JSON or YAML, for storing in a save slot with save.Store.
type Snapshot struct {
	// Version is SnapshotVersion.
	Version int `json:"version" yaml:"version"`
	// Quests holds every quest that is not Inactive, in book order.
	Quests []QuestRecord `json:"quests,omitempty" yaml:"quests,omitempty"`
}

// QuestRecord is one quest's state and objective progress in a Snapshot.
type QuestRecord struct {
	// ID is the quest's ID.
	ID string `json:"id" yaml:"id"`
	// State is Active, Completed, Failed or Abandoned.
	State State `json:"state" yaml:"state"`
	// Progress maps objective IDs to their progress; objectives with no progress are left out.
	Progress map[string]int `json:"progress,omitempty" yaml:"progress,omitempty"`
}

// Snapshot returns l's progress. It shares no memory with l.
func (l *Log) Snapshot() Snapshot {
	s := Snapshot{Version: SnapshotVersion}
	for i := range l.quests {
		p := &l.quests[i]
		if p.state == Inactive {
			continue
		}
		rec := QuestRecord{ID: l.book.Quests[i].ID, State: p.state}
		for j, n := range p.counts {
			if n == 0 {
				continue
			}
			if rec.Progress == nil {
				rec.Progress = make(map[string]int)
			}
			rec.Progress[l.book.Quests[i].Objectives[j].ID] = n
		}
		s.Quests = append(s.Quests, rec)
	}
	return s
}

// Restore replaces l's progress with s, which must come from a Log running the same book. It checks s first and leaves l unchanged when s is invalid (errors wrap ErrInvalidSnapshot). Restore delivers no updates and starts no quests; call StartReady afterwards if the book has auto-start quests.
//
// Besides IDs and ranges, Restore refuses progress a Log cannot reach: a recorded quest whose prerequisite is unrecorded, or is not Completed when it is not Repeatable (a completed prerequisite stays completed unless it repeats); an abandoned quest with progress; progress on an objective of an ordered quest while an earlier required objective is incomplete; and an active quest whose required objectives are all complete.
//
// The zero Snapshot (version 0 and no quests) means no progress: Restore resets every quest to Inactive. That is what a save slot written before the game tracked quests decodes to.
//
// A snapshot written before a content change that removes a quest or objective, lowers a count, adds a prerequisite, or turns objectives optional so an active quest would already be complete is refused; declare the removed or renamed content in a version 2 book and restore it with RestoreContent, or migrate it with a save.Migration.
func (l *Log) Restore(s Snapshot) error {
	next, err := l.prepareRestore(s)
	if err != nil {
		return err
	}
	l.quests = next
	return nil
}

func (l *Log) prepareRestore(s Snapshot) ([]progress, error) {
	if s.Version == 0 && len(s.Quests) == 0 {
		return l.emptyProgress(), nil
	}
	if s.Version != SnapshotVersion {
		return nil, fmt.Errorf("%w: unsupported version %d (want %d)", ErrInvalidSnapshot, s.Version, SnapshotVersion)
	}
	next := l.emptyProgress()
	seen := make([]bool, len(l.quests))
	for _, rec := range s.Quests {
		i, ok := l.index[rec.ID]
		if !ok {
			return nil, fmt.Errorf("%w: %w: %q", ErrInvalidSnapshot, ErrUnknownQuest, rec.ID)
		}
		if seen[i] {
			return nil, fmt.Errorf("%w: quest %q recorded twice", ErrInvalidSnapshot, rec.ID)
		}
		seen[i] = true
		switch rec.State {
		case Active, Completed, Failed, Abandoned:
		default:
			return nil, fmt.Errorf("%w: quest %q has state %s", ErrInvalidSnapshot, rec.ID, rec.State)
		}
		q := &l.book.Quests[i]
		next[i].state = rec.State
		for objID, n := range rec.Progress {
			j := slices.IndexFunc(q.Objectives, func(o Objective) bool { return o.ID == objID })
			if j < 0 {
				return nil, fmt.Errorf("%w: %w: %q in quest %q", ErrInvalidSnapshot, ErrUnknownObjective, objID, rec.ID)
			}
			if n < 0 || n > q.Objectives[j].Required() {
				return nil, fmt.Errorf("%w: quest %q objective %q progress %d is outside [0, %d]", ErrInvalidSnapshot, rec.ID, objID, n, q.Objectives[j].Required())
			}
			next[i].counts[j] = n
		}
		if rec.State == Abandoned && slices.ContainsFunc(next[i].counts, func(n int) bool { return n != 0 }) {
			return nil, fmt.Errorf("%w: abandoned quest %q has progress", ErrInvalidSnapshot, rec.ID)
		}
		if q.Ordered {
			if err := checkOrderedProgress(q, next[i].counts); err != nil {
				return nil, err
			}
		}
		if rec.State == Active && requiredDone(q, next[i].counts) {
			return nil, fmt.Errorf("%w: active quest %q has every required objective complete", ErrInvalidSnapshot, rec.ID)
		}
	}
	// Prerequisites are checked once every record is known, since a record may name a quest recorded after it.
	for i := range next {
		if next[i].state == Inactive {
			continue
		}
		q := &l.book.Quests[i]
		for _, req := range q.Requires {
			r := l.index[req]
			switch st := next[r].state; {
			case st == Inactive:
				return nil, fmt.Errorf("%w: quest %q is %s but its prerequisite %q never started", ErrInvalidSnapshot, q.ID, next[i].state, req)
			case st != Completed && !l.book.Quests[r].Repeatable:
				return nil, fmt.Errorf("%w: quest %q is %s but its prerequisite %q is %s", ErrInvalidSnapshot, q.ID, next[i].state, req, st)
			}
		}
	}
	return next, nil
}

func (l *Log) emptyProgress() []progress {
	out := make([]progress, len(l.quests))
	for i := range out {
		out[i].counts = make([]int, len(l.book.Quests[i].Objectives))
	}
	return out
}

// QuestChange reports a quest whose saved ID or state the book's content updates changed while a Log restored a snapshot with RestoreContent.
type QuestChange struct {
	// From is the quest ID the save recorded.
	From string
	// To is the quest it names now, or empty when the quest was retired and its progress dropped.
	To string
	// State is the state the save recorded.
	State State
	// NewState is the state the quest now has: State, or Inactive when the quest was retired, or Completed when clamping a lowered objective count completed an active quest.
	NewState State
	// Progress is the progress the save recorded, summed over the quest's objectives.
	Progress int
}

// ObjectiveChange reports objective progress the book's content updates changed while a Log restored a snapshot with RestoreContent.
type ObjectiveChange struct {
	// Quest is the current ID of the quest the progress belongs to.
	Quest string
	// From is the objective ID the save recorded.
	From string
	// To is the objective the progress now counts toward, or empty when the progress was dropped.
	To string
	// Progress is the progress the save recorded.
	Progress int
	// Count is the progress restored: it is below Progress when a lowered count clamped it, and 0 when the progress was dropped.
	Count int
}

// RestoreReport records the quest and objective content changes RestoreContent applied.
type RestoreReport struct {
	// Quests lists the changed quests in the snapshot's order.
	Quests []QuestChange
	// Objectives lists the changed objective progress, per quest in objective ID order.
	Objectives []ObjectiveChange
}

// RestoreContent replaces l's progress with s like Restore, but through the book's declared content updates: quests and objectives renamed or retired by a release keep a save restorable. Quest progress above a lowered objective count clamps to the new count and an active quest whose required objectives all become complete completes, objective progress on a retired objective with no replacement is dropped, and a retired quest's record is dropped. It returns every change it applied so the game can grant rewards or show a notice.
//
// RestoreContent still refuses a snapshot the changed book makes unreachable in other ways, such as a recorded quest whose new prerequisite never started or progress on an ordered quest's objective before an earlier required objective is complete; that needs a save.Migration. Restore stays strict for games without a migration policy.
func (l *Log) RestoreContent(s Snapshot) (RestoreReport, error) {
	next, report, err := l.prepareRestoreContent(s)
	if err != nil {
		return RestoreReport{}, err
	}
	l.quests = next
	return report, nil
}

func (l *Log) prepareRestoreContent(s Snapshot) ([]progress, RestoreReport, error) {
	var report RestoreReport
	if s.Version == 0 && len(s.Quests) == 0 {
		return l.emptyProgress(), report, nil
	}
	if s.Version != SnapshotVersion {
		return nil, RestoreReport{}, fmt.Errorf("%w: unsupported version %d (want %d)", ErrInvalidSnapshot, s.Version, SnapshotVersion)
	}
	next := l.emptyProgress()
	seen := make([]bool, len(l.quests))
	for _, rec := range s.Quests {
		total := 0
		for _, n := range rec.Progress {
			total += n
		}
		newID, retired, err := l.book.resolveQuestID(rec.ID)
		if err != nil {
			return nil, RestoreReport{}, fmt.Errorf("%w: %v", ErrInvalidSnapshot, err)
		}
		if retired {
			report.Quests = append(report.Quests, QuestChange{From: rec.ID, State: rec.State, NewState: Inactive, Progress: total})
			continue
		}
		i, ok := l.index[newID]
		if !ok {
			return nil, RestoreReport{}, fmt.Errorf("%w: %w: %q", ErrInvalidSnapshot, ErrUnknownQuest, rec.ID)
		}
		if seen[i] {
			return nil, RestoreReport{}, fmt.Errorf("%w: quest %q recorded twice", ErrInvalidSnapshot, newID)
		}
		seen[i] = true
		switch rec.State {
		case Active, Completed, Failed, Abandoned:
		default:
			return nil, RestoreReport{}, fmt.Errorf("%w: quest %q has state %s", ErrInvalidSnapshot, rec.ID, rec.State)
		}
		q := &l.book.Quests[i]
		counts := make([]int, len(q.Objectives))
		rules := l.book.questRules(q.ID)
		for _, objID := range slices.Sorted(maps.Keys(rec.Progress)) {
			n := rec.Progress[objID]
			if n < 0 {
				return nil, RestoreReport{}, fmt.Errorf("%w: quest %q objective %q progress %d is negative", ErrInvalidSnapshot, rec.ID, objID, n)
			}
			j := slices.IndexFunc(q.Objectives, func(o Objective) bool { return o.ID == objID })
			target := objID
			if j < 0 {
				var drop bool
				target, drop, err = rules.resolve(objID)
				if err != nil {
					return nil, RestoreReport{}, fmt.Errorf("%w: quest %q: %v", ErrInvalidSnapshot, rec.ID, err)
				}
				if drop {
					report.Objectives = append(report.Objectives, ObjectiveChange{Quest: q.ID, From: objID, Progress: n})
					continue
				}
				j = slices.IndexFunc(q.Objectives, func(o Objective) bool { return o.ID == target })
				if j < 0 {
					return nil, RestoreReport{}, fmt.Errorf("%w: %w: %q in quest %q", ErrInvalidSnapshot, ErrUnknownObjective, objID, rec.ID)
				}
			}
			required := q.Objectives[j].Required()
			count := min(n, required)
			if target != objID || count != n {
				report.Objectives = append(report.Objectives, ObjectiveChange{Quest: q.ID, From: objID, To: target, Progress: n, Count: count})
			}
			counts[j] = min(counts[j]+count, required)
		}
		if rec.State == Abandoned && slices.ContainsFunc(counts, func(n int) bool { return n != 0 }) {
			return nil, RestoreReport{}, fmt.Errorf("%w: abandoned quest %q has progress", ErrInvalidSnapshot, rec.ID)
		}
		if q.Ordered {
			if err := checkOrderedProgress(q, counts); err != nil {
				return nil, RestoreReport{}, err
			}
		}
		state := rec.State
		if state == Active && requiredDone(q, counts) {
			state = Completed
		}
		if newID != rec.ID || state != rec.State {
			report.Quests = append(report.Quests, QuestChange{From: rec.ID, To: newID, State: rec.State, NewState: state, Progress: total})
		}
		next[i].state = state
		next[i].counts = counts
	}
	// Prerequisites are checked once every record is known, since a record may name a quest recorded after it.
	for i := range next {
		if next[i].state == Inactive {
			continue
		}
		q := &l.book.Quests[i]
		for _, req := range q.Requires {
			r := l.index[req]
			switch st := next[r].state; {
			case st == Inactive:
				return nil, RestoreReport{}, fmt.Errorf("%w: quest %q is %s but its prerequisite %q never started", ErrInvalidSnapshot, q.ID, next[i].state, req)
			case st != Completed && !l.book.Quests[r].Repeatable:
				return nil, RestoreReport{}, fmt.Errorf("%w: quest %q is %s but its prerequisite %q is %s", ErrInvalidSnapshot, q.ID, next[i].state, req, st)
			}
		}
	}
	return next, report, nil
}

// checkOrderedProgress refuses progress on an objective of an ordered quest while a required objective before it is incomplete, which Log.objectiveState keeps locked.
func checkOrderedProgress(q *Quest, counts []int) error {
	for j, n := range counts {
		if n == 0 {
			continue
		}
		for k := range j {
			if !q.Objectives[k].Optional && counts[k] < q.Objectives[k].Required() {
				return fmt.Errorf("%w: ordered quest %q has progress on objective %q before %q is complete", ErrInvalidSnapshot, q.ID, q.Objectives[j].ID, q.Objectives[k].ID)
			}
		}
	}
	return nil
}

func requiredDone(q *Quest, counts []int) bool {
	for j, o := range q.Objectives {
		if !o.Optional && counts[j] < o.Required() {
			return false
		}
	}
	return true
}
