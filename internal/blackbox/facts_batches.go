package blackbox

// boundBatchFacts applies each batch's own caps.
func boundBatchFacts(f *FactsGroup) {
	if f.Host != nil {
		f.Host = boundHostFacts(f.Host)
	}
	if f.Changes != nil {
		f.Changes = boundChangeFacts(f.Changes)
	}
	if f.Expiry != nil {
		f.Expiry = boundExpiryFacts(f.Expiry)
	}
	if f.Platform != nil {
		f.Platform = boundPlatformFacts(f.Platform)
	}
	if f.Security != nil {
		f.Security = boundSecurityFacts(f.Security)
	}
}
