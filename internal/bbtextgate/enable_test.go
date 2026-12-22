package bbtextgate

import "testing"

func TestEnableForTestRestoresADoorNamedTwice(t *testing.T) {
	t.Run("on", func(t *testing.T) { EnableForTest(t, App, App) })
	if Enabled(App) {
		t.Fatal("the door stayed on after the test")
	}
}
