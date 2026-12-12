package ui

import "time"

// now is the clock animations, scroll glides, tooltips and undo grouping
// read. Tests replace it to control time.
var now = time.Now
