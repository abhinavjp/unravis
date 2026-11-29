package localci

type Specs struct {
	LogicalCores int     `json:"logicalCores"`
	RamGb        float64 `json:"ramGb"`
	FreeDiskGb   float64 `json:"freeDiskGb"`
	MinFreeGb    float64 `json:"minFreeGb"`
}
