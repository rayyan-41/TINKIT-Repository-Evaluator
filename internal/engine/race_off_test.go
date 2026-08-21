//go:build !race

package engine

// raceEnabled reports whether the binary was built with -race. The race
// detector multiplies wall-clock time several-fold, so a timing budget measured
// under it is measuring the detector, not the code -- and CI runs the whole
// suite with -race.
const raceEnabled = false
