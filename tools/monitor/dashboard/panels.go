// Package dashboard builds the Grafana dashboard of a monitored kaikid.
package dashboard

import "encoding/json"

// UIDs of the data sources the panels read.
const (
	Prometheus = "kaiki-prom"
	Tempo      = "kaiki-tempo"
)

type object = map[string]any

type query struct{ expr, legend string }

// panel is one chart; about is the text behind its (i).
type panel struct {
	title, about, unit string
	width              int
	queries            []query
	badFrom            float64 // of a stat: the value that turns it red
	table              bool    // legend as a table with mean and max
	negative, dashed   string  // regular expressions over series names
	traceql            string
}

type section struct {
	title  string
	height int
	kind   string // Grafana's panel type
	panels []panel
}

const columns = 24

// Build returns the dashboard as the JSON Grafana provisions.
func Build() ([]byte, error) {
	panels, y := []object{}, 0
	for _, s := range sections() {
		panels = append(panels, object{
			"id": len(panels) + 1, "type": "row", "title": s.title, "collapsed": false, "panels": []object{},
			"gridPos": object{"x": 0, "y": y, "w": columns, "h": 1},
		})
		x := 0
		y++
		for _, p := range s.panels {
			if x+p.width > columns {
				x = 0
				y += s.height
			}
			out := p.render(s.kind)
			out["id"], out["gridPos"] = len(panels)+1, object{"x": x, "y": y, "w": p.width, "h": s.height}
			panels = append(panels, out)
			x += p.width
		}
		y += s.height
	}
	return json.MarshalIndent(object{
		"uid": "kaikid", "title": "kaikid (dev)", "schemaVersion": 39, "refresh": "5s", "graphTooltip": 1,
		"time": object{"from": "now-15m", "to": "now"}, "panels": panels,
		"links": []object{{"title": "Traces", "type": "link", "url": TracesPath, "icon": "external link"}},
		"templating": object{"list": []object{{
			"name": "method", "label": "Method", "type": "query", "datasource": source("prometheus", Prometheus),
			"query": "label_values(kaikid_rpc_requests_total, method)", "refresh": 2,
			"includeAll": true, "allValue": ".*", "multi": true, "current": object{"text": "All", "value": "$__all"},
		}}},
	}, "", " ")
}

func source(kind, uid string) object { return object{"type": kind, "uid": uid} }

func (p panel) render(kind string) object {
	src := source("prometheus", Prometheus)
	targets := []object{}
	for i, q := range p.queries {
		targets = append(targets, object{
			"refId": string(rune('A' + i)), "datasource": src, "expr": q.expr, "legendFormat": q.legend,
			"instant": kind == "stat", "range": kind != "stat",
		})
	}
	if p.traceql != "" {
		src = source("tempo", Tempo)
		targets = append(targets, object{
			"refId": "A", "datasource": src, "queryType": "traceql", "query": p.traceql, "tableType": "traces", "limit": 50,
		})
	}
	defaults, options := object{"unit": p.unit}, object{}
	switch kind {
	case "stat":
		steps := []object{{"color": "green", "value": nil}}
		if p.badFrom > 0 {
			steps = append(steps, object{"color": "red", "value": p.badFrom})
		}
		defaults["thresholds"] = object{"mode": "absolute", "steps": steps}
	case "timeseries":
		defaults["custom"] = object{"fillOpacity": 10, "showPoints": "never", "spanNulls": 20000}
		options = object{"legend": p.legend(), "tooltip": object{"mode": "multi", "sort": "desc"}}
	}
	return object{
		"title": p.title, "description": p.about, "type": kind, "datasource": src, "targets": targets,
		"fieldConfig": object{"defaults": defaults, "overrides": p.overrides()}, "options": options,
	}
}

func (p panel) legend() object {
	if p.table {
		return object{"displayMode": "table", "placement": "right", "calcs": []string{"mean", "max"}, "sortBy": "Max", "sortDesc": true}
	}
	return object{"displayMode": "list", "placement": "bottom", "calcs": []string{}}
}

func (p panel) overrides() []object {
	out := []object{}
	add := func(pattern, id string, value any) {
		if pattern != "" {
			out = append(out, object{
				"matcher":    object{"id": "byRegexp", "options": pattern},
				"properties": []object{{"id": id, "value": value}},
			})
		}
	}
	add(p.negative, "custom.transform", "negative-Y")
	add(p.dashed, "custom.lineStyle", object{"fill": "dash", "dash": []int{10, 10}})
	return out
}
