package config

// Dev marks this tree as the dev build. It is true only on the `dev` branch, which lives
// next to main and is started on the VPS by hand; main never carries it. There is no switch to flip: a binary
// built from the dev branch always installs the dev modules, listens on 127.0.0.1 only and never starts the
// public tunnel (its data is a copy of production's, tunnel token included). Set it to false when the dev is
// merged into main.
const Dev = false

// buildDev is Dev, as a variable so tests can check both builds.
var buildDev = Dev
