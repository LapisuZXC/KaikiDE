package stack

import (
	"cmp"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/tools/monitor/dashboard"
)

// Addresses nobody opens by hand.
const (
	TracesAddress = "127.0.0.1:14318"
	tempoGRPC     = "127.0.0.1:19095"
)

type object = map[string]any

func addressEnv(program string) string { return "KAIKI_MONITOR_" + strings.ToUpper(program) }

// UsePrograms gives s Tempo, Prometheus and Grafana. getenv can move them to
// other addresses.
func (s *Stack) UsePrograms(getenv func(string) string) {
	at := func(name, fallback string) string { return cmp.Or(getenv(addressEnv(name)), fallback) }
	tempo, prom, grafana := at("tempo", "127.0.0.1:13200"), at("prometheus", "127.0.0.1:19090"), at("grafana", "127.0.0.1:13000")
	s.Programs = []Program{
		{Name: "tempo", Address: tempo, Ready: httpOK(tempo, "/ready"),
			Prepare: func(ctx context.Context) (Service, error) { return s.tempo(ctx, tempo) }},
		{Name: "prometheus", Address: prom, Ready: httpOK(prom, "/-/ready"),
			Prepare: func(ctx context.Context) (Service, error) { return s.prometheus(ctx, prom) }},
		{Name: "grafana", Address: grafana, Ready: httpOK(grafana, "/api/health"),
			Prepare: func(ctx context.Context) (Service, error) { return s.grafana(ctx, grafana, prom, tempo) }},
	}
}

func (s *Stack) tempo(ctx context.Context, address string) (Service, error) {
	root, err := s.fetchPackage(ctx, "tempo", "3.1.2-1")
	if err != nil {
		return Service{}, err
	}
	host, port := splitAddress(address)
	grpcHost, grpcPort := splitAddress(tempoGRPC)
	data, config := filepath.Join(s.Cache, "data", "tempo"), filepath.Join(s.Cache, "tempo.yml")
	// Every path left out here is one under /var/tempo.
	err = writeJSON(config, object{
		"target": "all", "stream_over_http_enabled": true, "usage_report": object{"reporting_enabled": false},
		"server": object{
			"http_listen_address": host, "http_listen_port": port,
			"grpc_listen_address": grpcHost, "grpc_listen_port": grpcPort, "log_level": "warn",
		},
		"distributor":   object{"receivers": object{"otlp": object{"protocols": object{"http": object{"endpoint": TracesAddress}}}}},
		"live_store":    object{"wal": object{"path": data + "/live"}, "shutdown_marker_dir": data + "/shutdown"},
		"block_builder": object{"wal": object{"path": data + "/block-builder"}},
		// Its last job would be waited for 30 s, though the scheduler has stopped by then.
		"backend_worker":    object{"finish_on_shutdown_timeout": "1s"},
		"backend_scheduler": object{"local_work_path": data + "/work"},
		"storage": object{"trace": object{
			"backend": "local", "wal": object{"path": data + "/wal"}, "local": object{"path": data + "/blocks"},
		}},
	})
	return Service{
		Name: unitPrefix + "tempo", MemoryMB: 600, Command: []string{root + "/usr/bin/tempo", "-config.file=" + config},
		// Go frees memory in time only when it knows of a limit: without one Tempo
		// grew into MemoryMax and was killed after eight minutes.
		Env: []string{"GOMEMLIMIT=450MiB"},
	}, err
}

func (s *Stack) prometheus(ctx context.Context, address string) (Service, error) {
	root, err := s.fetchPackage(ctx, "prometheus", "3.17.0-1")
	if err != nil {
		return Service{}, err
	}
	config := filepath.Join(s.Cache, "prometheus.yml")
	err = writeJSON(config, object{
		"global": object{"scrape_interval": "5s"},
		"scrape_configs": []object{{
			"job_name": "kaikid", "metrics_path": "/prometheus",
			"static_configs": []object{{"targets": []string{"kaikid:80"}, "labels": object{"__unix_socket__": s.MetricsSocket()}}},
		}},
	})
	return Service{Name: unitPrefix + "prometheus", MemoryMB: 300, Command: []string{
		root + "/usr/bin/prometheus", "--config.file=" + config, "--storage.tsdb.path=" + filepath.Join(s.Cache, "data", "prometheus"),
		"--storage.tsdb.retention.time=3d", "--web.listen-address=" + address,
	}}, err
}

func (s *Stack) grafana(ctx context.Context, address, prom, tempo string) (Service, error) {
	root, err := s.fetchPackage(ctx, "grafana", "13.4.0-1")
	if err != nil {
		return Service{}, err
	}
	binary, home := root+"/usr/bin/grafana", root+"/usr/share/grafana"
	plugins, data := filepath.Join(s.Cache, "grafana-plugins"), filepath.Join(s.Cache, "data", "grafana")
	// The Arch package comes without the plugins for its data sources.
	for id, version := range map[string]string{"prometheus": "13.3.2", "tempo": "13.5.1", "grafana-exploretraces-app": "3.2.1"} {
		if err := s.fetchPlugin(ctx, binary, home, plugins, id, version); err != nil {
			return Service{}, err
		}
	}
	provisioning, err := s.provisionGrafana(prom, tempo)
	host, port, _ := net.SplitHostPort(address)
	return Service{
		Name: unitPrefix + "grafana", MemoryMB: 600, Command: []string{binary, "server", "--homepath=" + home},
		Env: []string{
			"GF_SERVER_HTTP_ADDR=" + host, "GF_SERVER_HTTP_PORT=" + port,
			// A web page that points its own name at 127.0.0.1 gets no answer.
			"GF_SERVER_DOMAIN=" + host, "GF_SERVER_ENFORCE_DOMAIN=true",
			"GF_PATHS_DATA=" + data, "GF_PATHS_LOGS=" + data + "/log", "GF_PATHS_PLUGINS=" + plugins, "GF_PATHS_PROVISIONING=" + provisioning,
			// A viewer may not open traces outside a dashboard.
			"GF_AUTH_ANONYMOUS_ENABLED=true", "GF_AUTH_ANONYMOUS_ORG_ROLE=Editor",
			"GF_ANALYTICS_REPORTING_ENABLED=false", "GF_ANALYTICS_CHECK_FOR_UPDATES=false",
			"GF_ANALYTICS_CHECK_FOR_PLUGIN_UPDATES=false", "GF_PLUGINS_PREINSTALL_DISABLED=true",
		},
	}, err
}

func (s *Stack) provisionGrafana(prom, tempo string) (string, error) {
	dir, dashboards := filepath.Join(s.Cache, "provisioning"), filepath.Join(s.Cache, "dashboards")
	board, err := dashboard.Build()
	if err != nil {
		return "", err
	}
	for path, content := range map[string]any{
		filepath.Join(dir, "datasources", "kaiki.yaml"): object{"apiVersion": 1, "datasources": []object{
			{"name": "Prometheus", "uid": dashboard.Prometheus, "type": "prometheus", "access": "proxy", "isDefault": true,
				"url": "http://" + prom, "jsonData": object{"timeInterval": "5s"}},
			{"name": "Tempo", "uid": dashboard.Tempo, "type": "tempo", "access": "proxy", "url": "http://" + tempo},
		}},
		filepath.Join(dir, "plugins", "kaiki.yaml"): object{"apiVersion": 1, "apps": []object{
			{"type": "grafana-exploretraces-app", "org_id": 1, "disabled": false},
		}},
		filepath.Join(dir, "dashboards", "kaiki.yaml"): object{"apiVersion": 1, "providers": []object{
			{"name": "kaiki", "type": "file", "options": object{"path": dashboards}},
		}},
		filepath.Join(dashboards, "kaikid.json"): json.RawMessage(board),
	} {
		if err := writeJSON(path, content); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// writeJSON also serves for YAML, which JSON is a part of.
func writeJSON(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func splitAddress(address string) (string, int) {
	host, port, _ := net.SplitHostPort(address)
	n, _ := strconv.Atoi(port)
	return host, n
}

func httpOK(address, path string) func(context.Context) bool {
	return func(ctx context.Context) bool {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+path, nil)
		if err != nil {
			return false
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}
}
