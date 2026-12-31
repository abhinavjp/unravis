//go:build windows

package blackbox

func readBatchFacts(f *FactsGroup) {
	readHostFacts(f)
	readChangeFacts(f)
	readExpiryFacts(f)
	readPlatformFacts(f)
	readSecurityFacts(f)
}
