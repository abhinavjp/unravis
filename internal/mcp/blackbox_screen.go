package mcp

// OwnBlackboxLimit gives this bridge its own Blackbox call budget and list cache, apart from the one the command line shares. It is for
// the dashboard's own screen, whose reads are a person pressing buttons.
func (b *Bridge) OwnBlackboxLimit() { b.bb = &bbState{} }
