package configsvc

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func expectEqual(t *testing.T, want, got any) {
	t.Helper()
	if reflect.DeepEqual(want, got) || fmt.Sprint(want) == fmt.Sprint(got) {
		return
	}
	t.Fatalf("want %v, got %v", want, got)
}

func expectTrue(t *testing.T, value bool) {
	t.Helper()
	if !value {
		t.Fatal("expected true")
	}
}

func expectFalse(t *testing.T, value bool) {
	t.Helper()
	if value {
		t.Fatal("expected false")
	}
}

func expectNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func expectError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
}

func expectEmpty(t *testing.T, value any) {
	t.Helper()
	if v := reflect.ValueOf(value); v.IsValid() && v.Len() != 0 {
		t.Fatalf("expected empty, got %v", value)
	}
}

func expectLen(t *testing.T, value any, want int) {
	t.Helper()
	if got := reflect.ValueOf(value).Len(); got != want {
		t.Fatalf("want length %d, got %d", want, got)
	}
}

func expectContains(t *testing.T, text, part string) {
	t.Helper()
	if !strings.Contains(text, part) {
		t.Fatalf("%q does not contain %q", text, part)
	}
}

func expectNotEmpty(t *testing.T, value any) {
	t.Helper()
	if reflect.ValueOf(value).Len() == 0 {
		t.Fatal("expected a non-empty value")
	}
}
