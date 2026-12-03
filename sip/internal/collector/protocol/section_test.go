package protocol

import (
	"errors"
	"strings"
	"testing"
)

func TestParseSections(t *testing.T) {
	raw := "@@sip:begin\n" +
		"@@sip:section proc.stat.1\n" +
		"cpu  100 0 50 850 0 0 0 0 0 0\n" +
		"@@sip:section clock\n" +
		"100\n" +
		"@@sip:section unit:nginx\n" +
		"active\n" +
		"@@sip:end\n"
	got, err := ParseSections(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got["proc.stat.1"], "cpu") {
		t.Fatalf("missing proc.stat.1: %#v", got)
	}
	if got["clock"] != "100" {
		t.Fatalf("clock = %q", got["clock"])
	}
	if got["unit:nginx"] != "active" {
		t.Fatalf("unit section = %q", got["unit:nginx"])
	}
	kind, instance := SectionName("unit:nginx")
	if kind != "unit" || instance != "nginx" {
		t.Fatalf("SectionName = %q,%q", kind, instance)
	}
}

func TestParseSectionsTruncated(t *testing.T) {
	_, err := ParseSections("@@sip:begin\n@@sip:section a\nx\n")
	if !errors.Is(err, ErrTruncated) {
		t.Fatalf("want ErrTruncated, got %v", err)
	}
}

func TestParseSectionsEmpty(t *testing.T) {
	_, err := ParseSections("noise only")
	if !errors.Is(err, ErrNoSections) {
		t.Fatalf("want ErrNoSections, got %v", err)
	}
}
