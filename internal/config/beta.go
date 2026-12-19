package config

// Beta marks this tree as the beta build. It is true only on the beta branch (beta/order-desk), which lives
// next to main and is started on the VPS by hand; main never carries it. There is no switch to flip: a binary
// built from the beta branch always installs the beta modules, listens on 127.0.0.1 only and never starts the
// public tunnel (its data is a copy of production's, tunnel token included). Set it to false when the beta is
// merged into main.
const Beta = true

// buildBeta is Beta, as a variable so tests can check both builds.
var buildBeta = Beta
