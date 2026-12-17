package blackbox

// Fake PDH Process-object paths, used by the CLR and IIS identity tests.

func procIOPath(inst, counter string) string {
	return `\Process(` + inst + `)\` + counter
}

func procIOReading(inst, counter string, v float64) CounterReading {
	return CounterReading{Path: procIOPath(inst, counter), Value: v, OK: true}
}
