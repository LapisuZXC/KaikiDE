package syshealth_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
)

func TestFindBrokenReadsTheRepairScript(t *testing.T) {
	var asked string
	run := func(out string, err error) syshealth.Runner {
		return func(_ context.Context, name string, args ...string) ([]byte, error) {
			asked = name + " " + strings.Join(args, " ")
			return []byte(out), err
		}
	}
	got, err := syshealth.FindBroken(context.Background(), run("quickshell\trepair\told Qt\trebuild it\nhyprimate\tmanual\told ABI\tupdate\n", nil), "/lib/repair.sh", "/bin/kaiki")
	want := []syshealth.Broken{
		{Name: "quickshell", Problem: "old Qt", Plan: "rebuild it"},
		{Name: "hyprimate", Problem: "old ABI", Plan: "update", Manual: true},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("FindBroken = %+v, %v; want %+v", got, err, want)
	}
	if asked != "env KAIKI_BIN=/bin/kaiki /lib/repair.sh --list quickshell hyprimate" {
		t.Errorf("asked %q", asked)
	}
	if names := (syshealth.Report{Broken: got}).Repairable(); !reflect.DeepEqual(names, []string{"quickshell"}) {
		t.Errorf("Repairable = %v, want only quickshell", names)
	}

	if got, err := syshealth.FindBroken(context.Background(), run("", nil), "s", "k"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("nothing broken = %#v, %v; want an empty list", got, err)
	}
	// Names from the report end up on a command line, so only known ones pass.
	for _, out := range []string{"--yes\trepair\tx\ty\n", "quickshell\trepair\n", "bash: oops\n"} {
		if _, err := syshealth.FindBroken(context.Background(), run(out, nil), "s", "k"); err == nil {
			t.Errorf("FindBroken accepted %q", out)
		}
	}
	if _, err := syshealth.FindBroken(context.Background(), run("", errors.New("exit 1")), "s", "k"); err == nil {
		t.Error("FindBroken hid the script's failure")
	}
}

func TestNewlyBroken(t *testing.T) {
	qs := syshealth.Broken{Name: "quickshell", Problem: "Qt 6.12.0, 6.12.1"}
	later := syshealth.Broken{Name: "quickshell", Problem: "Qt 6.12.0, 6.12.2"}
	before := syshealth.Report{Broken: []syshealth.Broken{qs}}
	if got := syshealth.NewlyBroken(before, before); len(got) != 0 {
		t.Errorf("the same fault is new again: %+v", got)
	}
	if got := syshealth.NewlyBroken(before, syshealth.Report{Broken: []syshealth.Broken{later}}); len(got) != 1 {
		t.Errorf("another Qt later = %+v, want it announced", got)
	}
}
