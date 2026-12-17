package mcp

// OwnBlackboxLimit gives this bridge its own Blackbox call budget and list cache, apart from the one the command line shares. It is for
// the dashboard's own screen, whose reads are a person pressing buttons: one load is two counted reads, and a person changes a window
// more often than an AI tool asks, so the screen has 30 calls (15 loads) a minute instead of 6.
func (b *Bridge) OwnBlackboxLimit() { b.bb = &bbState{perMin: bbScreenCallsPerMin} }

const bbScreenCallsPerMin = 30
