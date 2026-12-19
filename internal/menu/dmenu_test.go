package menu_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
)

func TestDMenuPickerFuzzelWofiAndSanitize(t *testing.T) {
	t.Parallel()

	items := []menu.PickItem{
		{ID: "first", Label: "Alpha\x00icon", Description: "First\nitem"},
		{ID: "second", Label: "Beta", Description: "Second item"},
	}

	fuzzelRunner := &fakeRunner{
		bins: map[string]bool{"fuzzel": true, "rofi": true},
		handler: func(name string, _ []string, stdin []byte) ([]byte, []byte, error) {
			if name != "fuzzel" || strings.Contains(string(stdin), "\x00") || !strings.Contains(string(stdin), "Alphaicon  —  First item") {
				t.Errorf("unexpected fuzzel invocation: name=%q stdin=%q", name, string(stdin))
			}
			return []byte("1\n"), nil, nil
		},
	}
	got, err := menu.NewDMenuPicker(fuzzelRunner, "auto").Pick(context.Background(), "Menu", items)
	if err != nil || got.ID != "second" {
		t.Fatalf("fuzzel Pick = (%+v, %v), want second", got, err)
	}

	wofiRunner := &fakeRunner{
		bins: map[string]bool{"wofi": true},
		handler: func(_ string, _ []string, _ []byte) ([]byte, []byte, error) {
			return []byte("Alphaicon  —  First item\n"), nil, nil
		},
	}
	got, err = menu.NewDMenuPicker(wofiRunner, "wofi").Pick(context.Background(), "Menu", items)
	if err != nil || got.ID != "first" {
		t.Fatalf("wofi Pick = (%+v, %v), want first", got, err)
	}
}

func TestDMenuPickerRofiPasswordAndConfirm(t *testing.T) {
	t.Parallel()

	rofiRunner := &fakeRunner{
		bins: map[string]bool{"rofi": true},
		handler: func(_ string, args []string, _ []byte) ([]byte, []byte, error) {
			if slices.Contains(args, "-password") {
				if !slices.Contains(args, "-l") || slices.Contains(args, "-lines") {
					t.Errorf("rofi password args = %v, want -l 0 instead of -lines", args)
				}
				return []byte("topsecret\n"), nil, nil
			}
			return []byte("1\n"), nil, nil
		},
	}
	picker := menu.NewDMenuPicker(rofiRunner, "rofi")
	secret, err := picker.PromptSecret(context.Background(), "Wi-Fi Password")
	if err != nil || secret != "topsecret" {
		t.Fatalf("PromptSecret = (%q, %v), want topsecret", secret, err)
	}
	ok, err := picker.Confirm(context.Background(), "Confirm?")
	if err != nil || !ok {
		t.Fatalf("Confirm = (%t, %v), want true", ok, err)
	}
}

func TestDMenuPickerCancelAndUnavailable(t *testing.T) {
	t.Parallel()

	cancelRunner := &fakeRunner{
		bins: map[string]bool{"rofi": true},
		handler: func(_ string, _ []string, _ []byte) ([]byte, []byte, error) {
			return nil, nil, io.EOF
		},
	}
	picker := menu.NewDMenuPicker(cancelRunner, "rofi")
	if _, err := picker.Pick(context.Background(), "Cancel", []menu.PickItem{{ID: "a", Label: "A"}}); !errors.Is(err, menu.ErrCanceled) {
		t.Errorf("canceled Pick err = %v, want ErrCanceled", err)
	}
	if _, err := menu.NewDMenuPicker(&fakeRunner{}, "auto").Pick(context.Background(), "Menu", []menu.PickItem{{ID: "a", Label: "A"}}); !errors.Is(err, menu.ErrUnavailable) {
		t.Errorf("missing backend err = %v, want ErrUnavailable", err)
	}
}

func TestDMenuPickerWithRofiTheme(t *testing.T) {
	t.Parallel()

	var seenArgs [][]string
	rofiRunner := &fakeRunner{
		bins: map[string]bool{"rofi": true},
		handler: func(_ string, args []string, _ []byte) ([]byte, []byte, error) {
			seenArgs = append(seenArgs, args)
			if slices.Contains(args, "-password") {
				return []byte("pw\n"), nil, nil
			}
			return []byte("0\n"), nil, nil
		},
	}

	// Default picker omits -theme.
	if _, err := menu.NewDMenuPicker(rofiRunner, "rofi").Pick(context.Background(), "Menu", []menu.PickItem{{ID: "a", Label: "A"}}); err != nil {
		t.Fatalf("Pick without theme failed: %v", err)
	}
	if slices.Contains(seenArgs[0], "-theme") {
		t.Errorf("expected no -theme without WithRofiTheme, got %v", seenArgs[0])
	}

	// Configured picker passes -theme <path> for both Pick and PromptSecret.
	themed := menu.NewDMenuPicker(rofiRunner, "rofi").WithRofiTheme("/tmp/dmenu.rasi")
	if _, err := themed.Pick(context.Background(), "Menu", []menu.PickItem{{ID: "a", Label: "A"}}); err != nil {
		t.Fatalf("Pick with theme failed: %v", err)
	}
	if _, err := themed.PromptSecret(context.Background(), "Pass"); err != nil {
		t.Fatalf("PromptSecret with theme failed: %v", err)
	}
	for _, call := range seenArgs[1:] {
		idx := slices.Index(call, "-theme")
		if idx < 0 || idx+1 >= len(call) || call[idx+1] != "/tmp/dmenu.rasi" {
			t.Errorf("expected -theme /tmp/dmenu.rasi in args %v", call)
		}
	}
}

func TestDMenuPickerSurfacesStderrAndContextErrors(t *testing.T) {
	t.Parallel()

	errRunner := &fakeRunner{
		bins: map[string]bool{"fuzzel": true},
		handler: func(_ string, _ []string, _ []byte) ([]byte, []byte, error) {
			return nil, []byte("cannot connect to wayland display\n"), io.ErrUnexpectedEOF
		},
	}
	picker := menu.NewDMenuPicker(errRunner, "fuzzel")
	_, err := picker.Pick(context.Background(), "Menu", []menu.PickItem{{ID: "a", Label: "A"}})
	if err == nil || errors.Is(err, menu.ErrCanceled) || !strings.Contains(err.Error(), "wayland display") {
		t.Errorf("Pick stderr error = %v, want surfaced stderr error (not ErrCanceled)", err)
	}
	_, err = picker.PromptSecret(context.Background(), "Pass")
	if err == nil || errors.Is(err, menu.ErrCanceled) || !strings.Contains(err.Error(), "wayland display") {
		t.Errorf("PromptSecret stderr error = %v, want surfaced stderr error", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	silentRunner := &fakeRunner{
		bins: map[string]bool{"fuzzel": true},
		handler: func(_ string, _ []string, _ []byte) ([]byte, []byte, error) {
			return nil, nil, context.Canceled
		},
	}
	if _, err := menu.NewDMenuPicker(silentRunner, "fuzzel").Pick(ctx, "Menu", []menu.PickItem{{ID: "a", Label: "A"}}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled ctx Pick err = %v, want context.Canceled", err)
	}
}
