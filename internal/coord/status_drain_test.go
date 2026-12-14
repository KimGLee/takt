package coord

import "testing"

func TestStatusReportsADrain(t *testing.T) {
	c, err := New(Config{StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if st, err := c.Status(); err != nil || st.Draining {
		t.Fatalf("a coordinator that isn't draining: %+v %v", st.Draining, err)
	}
	c.mu.Lock()
	c.draining = true
	c.mu.Unlock()
	if st, err := c.Status(); err != nil || !st.Draining {
		t.Fatalf("a draining coordinator's status doesn't say so: %v", err)
	}
}
