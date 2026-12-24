// Package tui is the terminal UI of the reference CSMS, built with the
// Charm libraries (ADR 0003).
//
// [Model] is a Bubble Tea model. It gets the events of the engine through
// its Events API, keeps them in a fleet.Log and draws the screens from that
// state alone. So a screen is a function of the events, the time and the
// keys pressed. A replay draws them from the first events alone, at a time
// in the past.
//
// The texts that a Charge Point sends, such as its vendor or an idTag, can
// hold any character. Every one goes through [clean] before it reaches the
// terminal, so a Charge Point cannot send control sequences to it.
package tui
