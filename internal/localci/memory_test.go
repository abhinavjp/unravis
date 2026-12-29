package localci

import "testing"

func TestJudgeMemory(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		name   string
		free   uint64
		commit int
		held   bool
		want   bool
	}{
		{"room", 20 * gb, 60, false, false},
		{"little free memory", 7 * gb, 60, false, true},
		{"commit nearly full", 20 * gb, 89, false, true},
		{"held stays held just above the floor", 9 * gb, 60, true, true},
		{"held stays held just under the commit limit", 20 * gb, 87, true, true},
		{"held releases with a margin", 10 * gb, 85, true, false},
	} {
		if got, _ := judgeMemory(c.free, 64*gb, c.commit, c.held); got != c.want {
			t.Errorf("%s: hold=%v, want %v", c.name, got, c.want)
		}
	}
	if hold, _ := judgeMemory(3*gb, 16*gb, 60, true); hold {
		t.Error("a 16 GB PC with 3 GB free must take work again")
	}
}
