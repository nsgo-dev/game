// Package melee is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package melee is pixelfx's melee category: claw swipe, dagger flurry, double slash, hammer smash, heavy cleave, scythe reap, spear sweep, spin slash, sword slash, thrust, uppercut and whip crack, each a pixelfx.Effect a character acts out (pixelfx.Perform), registered as "melee/<name>" when the package is imported. Their size options (sword-slash's and spin-slash's radius, thrust's reach, whip-crack's length) are kept between 1 and 416 px, where pixelfx takes any number and a negative one crashes or hangs it.
package melee
