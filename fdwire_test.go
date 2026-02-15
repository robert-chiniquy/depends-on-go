package dependson

import (
	"testing"
)

func TestParseFDSpecFile(t *testing.T) {
	ft, err := parseFDSpec("file:logs/out.log")
	if err != nil {
		t.Fatal(err)
	}
	if ft.kind != "file" || ft.path != "logs/out.log" {
		t.Errorf("got %+v", ft)
	}
}

func TestParseFDSpecPipe(t *testing.T) {
	ft, err := parseFDSpec("pipe:redis.stdout")
	if err != nil {
		t.Fatal(err)
	}
	if ft.kind != "pipe" || ft.target != "redis" || ft.stream != "stdout" {
		t.Errorf("got %+v", ft)
	}
}

func TestParseFDSpecNull(t *testing.T) {
	ft, err := parseFDSpec("null")
	if err != nil {
		t.Fatal(err)
	}
	if ft.kind != "null" {
		t.Errorf("got %+v", ft)
	}
}

func TestParseFDSpecInherit(t *testing.T) {
	ft, err := parseFDSpec("inherit")
	if err != nil {
		t.Fatal(err)
	}
	if ft.kind != "inherit" {
		t.Errorf("got %+v", ft)
	}
}

func TestParseFDSpecRejectsUnknown(t *testing.T) {
	_, err := parseFDSpec("garbage")
	if err == nil {
		t.Fatal("expected error for unknown spec")
	}
}

func TestParseFDSpecRejectsEmptyFile(t *testing.T) {
	_, err := parseFDSpec("file:")
	if err == nil {
		t.Fatal("expected error for empty file path")
	}
}

func TestParseFDSpecRejectsBadPipe(t *testing.T) {
	_, err := parseFDSpec("pipe:nostream")
	if err == nil {
		t.Fatal("expected error for pipe without stream")
	}
}

func TestParseFDNumber(t *testing.T) {
	tests := []struct {
		key  string
		want int
	}{
		{"stdin", 0},
		{"stdout", 1},
		{"stderr", 2},
		{"3", 3},
		{"fd3", 3},
		{"fd10", 10},
	}
	for _, tc := range tests {
		got, err := parseFDNumber(tc.key)
		if err != nil {
			t.Errorf("parseFDNumber(%q): %v", tc.key, err)
			continue
		}
		if got != tc.want {
			t.Errorf("parseFDNumber(%q) = %d, want %d", tc.key, got, tc.want)
		}
	}
}

func TestParseFDNumberRejectsInvalid(t *testing.T) {
	_, err := parseFDNumber("garbage")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseFDSpecPipeWithFd(t *testing.T) {
	ft, err := parseFDSpec("pipe:api.fd3")
	if err != nil {
		t.Fatal(err)
	}
	if ft.target != "api" || ft.stream != "fd3" {
		t.Errorf("got %+v", ft)
	}
}
