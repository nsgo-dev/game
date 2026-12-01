// Package schedule is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package schedule evaluates wall-clock recurring resets (daily, weekly and monthly)
// and limited-time event windows from a versioned schedule.yaml file.
//
// Unlike game-clock timers in pkg/flow, schedules operate on real wall-clock time
// in IANA time zones (embedded via time/tzdata so minimal server containers work
// without system zoneinfo files). Every query takes now from the caller; games
// should pass server time (or a signed server timestamp on clients) rather than
// the player's device clock so changing the device time cannot farm resets or
// unlock events early.
//
// Package schedule imports no NSGo packages and can be linked into headless
// dedicated servers and backend daemons.
package schedule
