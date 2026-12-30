package blackbox

// cpuid runs the CPUID instruction. It reads the processor only.
func cpuid(leaf uint32) (eax, ebx, ecx, edx uint32)

// readHypervisor gives the hypervisor bit, the vendor signature and whether Hyper-V says this is the root partition.
func readHypervisor() (present bool, signature string, root, ok bool) {
	_, _, ecx, _ := cpuid(1)
	if ecx&(1<<31) == 0 {
		return false, "", false, true
	}
	maxLeaf, b, c, d := cpuid(0x40000000)
	var sig []byte
	for _, r := range []uint32{b, c, d} {
		sig = append(sig, byte(r), byte(r>>8), byte(r>>16), byte(r>>24)) //nolint:gosec // the four bytes of a register, one at a time
	}
	if string(sig) == "Microsoft Hv" && maxLeaf >= 0x40000003 {
		_, privileges, _, _ := cpuid(0x40000003)
		root = privileges&1 != 0 // CreatePartitions
	}
	return true, string(sig), root, true
}
