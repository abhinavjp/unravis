package blackbox

import "slices"

// SQLHeavyWarning is the plain load warning for the Heaviest queries check turned on outside the Deep level (owner decision
// D3, 17 Dec 2026: allow it, with a load warning). Every door says these words.
const SQLHeavyWarning = "Load warning: Heaviest queries is on outside the Deep level. It is one of the heavier checks: every 5 minutes SQL Server goes through its cached query statistics, which costs processor time on a busy server. Turn it off if the server is under pressure."

// SQLHeavyOutsideDeep says whether the Heaviest queries check (qhash) runs under a profile other than Deep.
func (c Config) SQLHeavyOutsideDeep() bool {
	return c.SQL != nil && c.SQLProfileName() != SQLProfileDeep && slices.Contains(c.SQLEffectiveExtras(), "qhash")
}

// ValidateSQL checks the SQL picks alone, for a question asked before the other settings are filled in.
func (c Config) ValidateSQL() error {
	if c.SQL == nil {
		return nil
	}
	return c.SQL.validate()
}
