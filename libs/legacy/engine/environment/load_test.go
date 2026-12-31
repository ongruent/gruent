package environment

import (
	"strings"
	"testing"
)

type testConfig struct {
	Name    string `env:"LOAD_TEST_NAME,required"`
	Port    int    `env:"LOAD_TEST_PORT"`
	Limit   uint64 `env:"LOAD_TEST_LIMIT"`
	Enabled bool   `env:"LOAD_TEST_ENABLED"`
	Default string `env:"LOAD_TEST_DEFAULT"`
	Ignored string
}

func TestLoad(t *testing.T) {
	t.Setenv("LOAD_TEST_NAME", "postgresql://user:p=ss@host/db?a=b")
	t.Setenv("LOAD_TEST_PORT", "9001")
	t.Setenv("LOAD_TEST_LIMIT", "10000")
	t.Setenv("LOAD_TEST_ENABLED", "true")
	t.Setenv("LOAD_TEST_DEFAULT", "")

	config := testConfig{Default: "fallback"}
	if err := Load(&config); err != nil {
		t.Fatal(err)
	}
	want := testConfig{Name: "postgresql://user:p=ss@host/db?a=b", Port: 9001, Limit: 10000, Enabled: true, Default: "fallback"}
	if config != want {
		t.Fatalf("got %+v, want %+v", config, want)
	}
}

func TestLoadTellsUnsetPointersApartFromZero(t *testing.T) {
	type config struct {
		Zero  *int `env:"LOAD_TEST_ZERO"`
		Unset *int `env:"LOAD_TEST_UNSET"`
	}
	t.Setenv("LOAD_TEST_ZERO", "0")
	t.Setenv("LOAD_TEST_UNSET", "")

	var got config
	if err := Load(&got); err != nil {
		t.Fatal(err)
	}
	if got.Zero == nil || *got.Zero != 0 || got.Unset != nil {
		t.Fatalf("got %+v", got)
	}

	t.Setenv("LOAD_TEST_ZERO", "none")
	if err := Load(&got); err == nil || !strings.Contains(err.Error(), "LOAD_TEST_ZERO must be an integer") {
		t.Fatalf("expected an invalid integer to be rejected, got %v", err)
	}
}

func TestLoadReportsEveryInvalidVariableWithoutItsValue(t *testing.T) {
	t.Setenv("LOAD_TEST_NAME", "")
	t.Setenv("LOAD_TEST_PORT", "s3cret")
	t.Setenv("LOAD_TEST_LIMIT", "-1")
	t.Setenv("LOAD_TEST_ENABLED", "maybe")

	err := Load(&testConfig{})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"LOAD_TEST_NAME", "LOAD_TEST_PORT", "LOAD_TEST_LIMIT", "LOAD_TEST_ENABLED"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not mention %s: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error contains a variable's value: %v", err)
	}
}

func TestLoadRejectsInvalidTargets(t *testing.T) {
	for _, target := range []any{nil, testConfig{}, (*testConfig)(nil)} {
		if err := Load(target); err == nil {
			t.Errorf("expected an error for %T", target)
		}
	}
}
