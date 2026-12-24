package localci

import "strings"

// factoryBranchReason is why a pull request or a push of a factory branch is kept off this PC.
const factoryBranchReason = "factory branch: the unattended worker wrote this code, so it runs on GitHub's machines and never on this PC"

// FactoryBranch reports whether ref is a branch the Factory opens for code the unattended worker wrote
// (claude/<item>-factory, tools/factory/conduct/replenish.mjs and tools/factory/isolation/launcher.mjs).
//
// The runner opens that pull request as the owner, from a branch of this repository, so neither the author nor
// the pushed-by checks can tell it from the owner's own work. The name can: the runner picks it, not the worker.
// The rule is wider than the name the runner uses (any prefix, any case), so a slip there still ends in a refusal.
func FactoryBranch(ref string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(ref)), "-factory")
}
