// Package knikkerbaan checks, simulates and explains GraviTrax marble runs
// written in gravi notation.
//
// knikkerbaan is a Go port of gravi (Game::MarbleRun) by Wolfgang Friebel,
// https://github.com/wofr06/marblerun, and is licensed under the GPL-3.0.
//
// The work is split in packages:
//
//   - catalog: elements, sets, tile rules and rails
//   - notation: parse and check run notation
//   - sim: move marbles through a run
//   - inventory: count needed and owned elements
//   - instructions: building instructions as text
package knikkerbaan
