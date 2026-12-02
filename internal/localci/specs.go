package localci

type Specs struct {
	LogicalCores int     `json:"logicalCores"`
	RamGb        float64 `json:"ramGb,omitempty"`
	FreeDiskGb   float64 `json:"freeDiskGb,omitempty"`
	MinFreeGb    float64 `json:"minFreeGb,omitempty"`
}
