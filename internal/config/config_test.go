package config

import "testing"

func TestParse(t *testing.T) {
	c, err := Parse([]byte(`
capabilities:
  - id: a
    adapter: dify
    endpoint: http://dify/v1
consumers:
  - id: app
    key_env: X
`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":8080" || len(c.Capabilities) != 1 || c.Consumers[0].KeyEnv != "X" {
		t.Fatalf("cfg = %+v", c)
	}
	if _, err := Parse([]byte("capabilities:\n  - id: a\n    adapter: dify\n  - id: a\n    adapter: dify\n")); err == nil {
		t.Fatal("expected duplicate id error")
	}
	if _, err := Parse([]byte("capabilities:\n  - id: a\n")); err == nil {
		t.Fatal("expected missing adapter error")
	}
}

func TestExampleConfigLoads(t *testing.T) {
	t.Setenv("WAYPORT_DEMO_KEY", "x")
	if _, err := Load("../../examples/wayport.yaml"); err != nil {
		t.Fatal(err)
	}
}
