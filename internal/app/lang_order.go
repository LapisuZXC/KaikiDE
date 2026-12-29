package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/lang"
	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
	"github.com/LapisuZXC/KaikiDE/internal/platform/jsonkeep"
)

func langOrderFile() string { return filepath.Join(kaikiConfigRoot(), "kaiki", "lang.json") }

// loadLangOrder returns no order when there is no file.
func loadLangOrder() (lang.Order, error) {
	path := langOrderFile()
	raw, err := os.ReadFile(path) //nolint:gosec // G304: kaiki's own config file
	if errors.Is(err, fs.ErrNotExist) {
		return lang.Order{}, nil
	}
	if err != nil {
		return lang.Order{}, err
	}
	o, err := lang.ParseOrder(raw)
	if err != nil {
		return lang.Order{}, fmt.Errorf("%s: %w; using the usual order", path, err)
	}
	return o, nil
}

// langOrder is loadLangOrder for a key press or the bar, which have nowhere to
// report a broken file: every `kaiki lang` in a terminal does.
func langOrder() lang.Order {
	o, err := loadLangOrder()
	if err != nil {
		return lang.Order{}
	}
	return o
}

// execLangOrder shows, writes or removes the order.
func execLangOrder(ctx context.Context, svc *lang.Service, a langArgs, stdout, stderr io.Writer) error {
	if a.cmd == "order" && len(a.order) == 0 {
		o, err := loadLangOrder()
		if err != nil {
			return err
		}
		return printLangOrder(stdout, "", o, a.asJSON)
	}
	o := lang.Order{Order: a.order}
	if a.cmd == "order" {
		if err := o.Validate(); err != nil {
			return err
		}
		if st, err := svc.State(ctx); err == nil {
			for _, id := range o.Missing(st) {
				_, _ = fmt.Fprintf(stderr, "kaiki lang: %s is not there now; it takes its place once it is\n", id)
			}
		}
	}
	prefix := "dry run: "
	if !a.dryRun {
		prefix = ""
		if err := saveLangOrder(o); err != nil {
			return err
		}
	}
	return printLangOrder(stdout, prefix, o, a.asJSON)
}

// saveLangOrder removes the file for an empty order, unless it also holds keys
// this version does not know.
func saveLangOrder(o lang.Order) error {
	path := langOrderFile()
	unlock, err := dirlock.Lock(path)
	if err != nil {
		return err
	}
	defer unlock()
	was, err := readIfExists(path)
	if err != nil {
		return err
	}
	if len(o.Order) == 0 && jsonkeep.HasUnknown[lang.Order](was) {
		o.Order = []string{}
	} else if len(o.Order) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	raw, err := jsonkeep.Marshal[lang.Order](was, o)
	if err != nil {
		// Setting an order is the way out of a file that does not parse.
		raw, err = jsonkeep.Marshal[lang.Order](nil, o)
	}
	if err != nil {
		return err
	}
	return atomicfile.Write(path, raw, 0o600)
}

func printLangOrder(w io.Writer, prefix string, o lang.Order, asJSON bool) error {
	if asJSON {
		if o.Order == nil {
			o.Order = []string{}
		}
		return writeJSONLine(w, o)
	}
	text := strings.Join(o.Order, ", ")
	if text == "" {
		text = "Hyprland's layouts, then the input methods"
	}
	_, err := fmt.Fprintf(w, "%sorder: %s\n", prefix, text)
	return err
}
