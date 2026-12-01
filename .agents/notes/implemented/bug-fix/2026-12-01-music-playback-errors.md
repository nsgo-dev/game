# Agent Note: surface music playback errors

Status: implemented

## Problem

`sound.Music` stopped tracks when a player failed to load or decode, but dropped the error. Applications could not explain missing music or distinguish an unsupported asset from a normal end.

## Decision

`Music.OnError` receives each permanent player error on the engine goroutine. `audio.NotAllowed` remains excluded because it is an expected autoplay or capability block represented by `Blocked` and retried by `Mixer.Unblock`.

## Consequences

Games can log or present permanent music failures while existing stop and crossfade behavior stays unchanged. Callers must keep the callback lightweight and handle platform-specific audio errors. The callback receives the underlying audio error; the source identity remains the caller's responsibility when selecting a track.

## Alternatives considered

Adding a last-error accessor was rejected because it would require polling and would lose failures when tracks are replaced. Changing the mixer-wide callback was rejected because music owners need per-track context and existing effect error behavior is unrelated.
