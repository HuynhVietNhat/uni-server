package httpx

import "testing"

func TestParsePage(t *testing.T) {
	limit, offset, problem := parsePage("", "")
	if problem != "" || limit != defaultPageSize || offset != 0 {
		t.Errorf("defaults = %d, %d, %q", limit, offset, problem)
	}

	limit, offset, problem = parsePage("10", "20")
	if problem != "" || limit != 10 || offset != 20 {
		t.Errorf("parsePage(10, 20) = %d, %d, %q", limit, offset, problem)
	}

	for _, params := range [][2]string{{"0", ""}, {"201", ""}, {"abc", ""}, {"", "-1"}, {"", "x"}} {
		if _, _, problem := parsePage(params[0], params[1]); problem == "" {
			t.Errorf("parsePage(%q, %q) accepted invalid input", params[0], params[1])
		}
	}
}
