package mitm

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"

	"cursor-inner/internal/logx"
)

// Cursor 3.26 起通过 AnalyticsService/BootstrapStatsig 下发 statsig 初始化结果：
// BootstrapStatsigResponse{1 config string（statsig initialize JSON）, 2 generated_at_ms}。
// config.feature_gates / config.dynamic_configs 以 hash_used（实测 djb2）后的名字为键。
//  1. agent_host_local_loop 控制是否走本地循环（RunInference），默认压成 false 保持后端循环；
//  2. Cursor 3.34 启用 nal_websocket_client / run_inference_websocket_client 等开关时会经内嵌
//     WebSocket 绕过代理与 MITM，http1_keepalive_disabled 开启时会切到 nodeOptions.agent=false
//     绕过 followClientProxy，http2_proxy_tunnel_disabled 开启时会关掉 HTTP/2 代理隧道，
//     quic_udp_reachability_probe 则直接发 UDP 探针——这些代理绕过项始终压成 false，
//     让请求继续走遵循代理设置的 HTTP/1.1 通道。
//
// 其余字段一字不动；改过的 config 也就是客户端会缓存的那份。
const (
	bootstrapStatsigPath = "/aiserver.v1.AnalyticsService/BootstrapStatsig"
	localLoopGate        = "agent_host_local_loop"
)

var forcedOffGates = []string{localLoopGate}

var proxyBypassGates = []string{
	"nal_websocket_client",
	"agent_websocket_cold_pool_dial",
	"ws_dark_durability_probe",
	"quic_udp_reachability_probe",
	"http1_keepalive_disabled",
	"http2_proxy_tunnel_disabled",
}

var proxyBypassConfigs = []string{
	"run_inference_websocket_client",
}

func statsigDJB2(s string) string {
	var h int32
	for _, r := range s {
		h = (h << 5) - h + int32(r)
	}
	return strconv.FormatUint(uint64(uint32(h)), 10)
}

func statsigGateKey(name, hashUsed string) string {
	switch strings.ToLower(hashUsed) {
	case "none":
		return name
	case "sha256":
		sum := sha256.Sum256([]byte(name))
		return base64.StdEncoding.EncodeToString(sum[:])
	default: // djb2 是 statsig 客户端 SDK 的默认
		return statsigDJB2(name)
	}
}

func statsigCandidateKeys(name, hashUsed string) []string {
	k := statsigGateKey(name, hashUsed)
	if k == name {
		return []string{name}
	}
	return []string{k, name}
}

// forcedGateValue 是 localLoopGate 改写后的取值：默认 false；CURSOR_INNER_FORCE_LOCAL_LOOP=1（仅供测试）时为 true，
// 让未被灰度选中的账号也走本地循环，验证原生 RunInference 回答。
func forcedGateValue() string {
	if os.Getenv("CURSOR_INNER_FORCE_LOCAL_LOOP") == "1" {
		return "true"
	}
	return "false"
}

// forceGatesOff 把 config 里列出的门的 value 改成 forcedGateValue()（默认 false）。返回改动过的门名。
func forceGatesOff(config string, gates []string) (string, []string, error) {
	targets := make(map[string]string, len(gates))
	want := forcedGateValue()
	for _, name := range gates {
		targets[name] = want
	}
	return rewriteStatsigConfig(config, gates, targets, nil)
}

func desiredStatsigGates() ([]string, map[string]string) {
	order := make([]string, 0, 1+len(proxyBypassGates))
	targets := make(map[string]string, 1+len(proxyBypassGates))
	// CURSOR_INNER_KEEP_LOCAL_LOOP=1 仅供测试：保留官方下发的本地循环门；代理绕过门仍始终压成 false。
	if forcedGateValue() == "true" {
		order = append(order, localLoopGate)
		targets[localLoopGate] = "true"
	} else if os.Getenv("CURSOR_INNER_KEEP_LOCAL_LOOP") != "1" {
		order = append(order, localLoopGate)
		targets[localLoopGate] = "false"
	}
	for _, name := range proxyBypassGates {
		order = append(order, name)
		targets[name] = "false"
	}
	return order, targets
}

func rewriteStatsigConfig(config string, gateOrder []string, gateTargets map[string]string, disableConfigs []string) (string, []string, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(config), &top); err != nil {
		return config, nil, err
	}
	var hashUsed string
	if h, ok := top["hash_used"]; ok {
		_ = json.Unmarshal(h, &hashUsed)
	}
	var changed []string

	if rawGates, ok := top["feature_gates"]; ok && len(gateOrder) > 0 {
		var fg map[string]map[string]json.RawMessage
		if err := json.Unmarshal(rawGates, &fg); err != nil {
			return config, nil, err
		}
		gatesChanged := false
		for _, name := range gateOrder {
			want := gateTargets[name]
			for _, k := range statsigCandidateKeys(name, hashUsed) {
				g, ok := fg[k]
				if !ok || string(bytes.TrimSpace(g["value"])) == want {
					continue
				}
				g["value"] = json.RawMessage(want)
				changed = append(changed, name)
				gatesChanged = true
			}
		}
		if gatesChanged {
			nb, err := json.Marshal(fg)
			if err != nil {
				return config, nil, err
			}
			top["feature_gates"] = nb
		}
	}

	if rawConfigs, ok := top["dynamic_configs"]; ok && len(disableConfigs) > 0 {
		var dc map[string]map[string]json.RawMessage
		if err := json.Unmarshal(rawConfigs, &dc); err != nil {
			return config, nil, err
		}
		configsChanged := false
		for _, name := range disableConfigs {
			for _, k := range statsigCandidateKeys(name, hashUsed) {
				entry, ok := dc[k]
				if !ok {
					continue
				}
				rawVal, ok := entry["value"]
				if !ok {
					continue
				}
				var val map[string]json.RawMessage
				if err := json.Unmarshal(rawVal, &val); err != nil {
					continue
				}
				cur, ok := val["enabled"]
				if !ok || string(bytes.TrimSpace(cur)) == "false" {
					continue
				}
				val["enabled"] = json.RawMessage("false")
				nv, err := json.Marshal(val)
				if err != nil {
					return config, nil, err
				}
				entry["value"] = nv
				changed = append(changed, name)
				configsChanged = true
			}
		}
		if configsChanged {
			nb, err := json.Marshal(dc)
			if err != nil {
				return config, nil, err
			}
			top["dynamic_configs"] = nb
		}
	}

	if len(changed) == 0 {
		return config, nil, nil
	}
	out, err := json.Marshal(top)
	if err != nil {
		return config, nil, err
	}
	return string(out), changed, nil
}

// rewriteBootstrapBody 改 BootstrapStatsigResponse（proto 或 Connect JSON，未压缩）。
func rewriteBootstrapBody(body []byte, contentType string) ([]byte, []string, error) {
	gateOrder, gateTargets := desiredStatsigGates()
	if strings.Contains(strings.ToLower(contentType), "json") {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(body, &m); err != nil {
			return body, nil, err
		}
		var cfg string
		if err := json.Unmarshal(m["config"], &cfg); err != nil {
			return body, nil, err
		}
		next, changed, err := rewriteStatsigConfig(cfg, gateOrder, gateTargets, proxyBypassConfigs)
		if err != nil || len(changed) == 0 {
			return body, nil, err
		}
		m["config"], _ = json.Marshal(next)
		out, err := json.Marshal(m)
		return out, changed, err
	}
	var out []byte
	var changed []string
	rest := body
	for len(rest) > 0 {
		num, typ, n := protowire.ConsumeTag(rest)
		if n < 0 {
			return body, nil, protowire.ParseError(n)
		}
		m := protowire.ConsumeFieldValue(num, typ, rest[n:])
		if m < 0 {
			return body, nil, protowire.ParseError(m)
		}
		field := rest[:n+m]
		if num == 1 && typ == protowire.BytesType {
			v, _ := protowire.ConsumeBytes(rest[n:])
			next, c, err := rewriteStatsigConfig(string(v), gateOrder, gateTargets, proxyBypassConfigs)
			if err != nil {
				return body, nil, err
			}
			if len(c) > 0 {
				changed = append(changed, c...)
				field = protowire.AppendString(protowire.AppendTag(nil, 1, protowire.BytesType), next)
			}
		}
		out = append(out, field...)
		rest = rest[n+m:]
	}
	if len(changed) == 0 {
		return body, nil, nil
	}
	return out, changed, nil
}

func (s *Server) bootstrapStatsig(w http.ResponseWriter, r *http.Request) {
	// 只接受 gzip 或不压缩的回包，才改得了。
	r.Header.Set("Accept-Encoding", "gzip")
	reqBody, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	resp, err := s.do(r.Context(), r, reqBody, false)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	noteUnauthorized(r, resp.StatusCode)
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	out, enc := raw, resp.Header.Get("Content-Encoding")
	if resp.StatusCode == http.StatusOK {
		if next, changed, err := rewriteStatsig(raw, enc, resp.Header.Get("Content-Type")); err != nil {
			slog.Warn("statsig 下发读不懂，原样转交", "err", err, logx.FileOnly)
		} else if len(changed) > 0 {
			out, enc = next, ""
			slog.Debug("已在 statsig 下发里改写门", "gates", strings.Join(changed, ","), "local_loop", forcedGateValue())
		}
	}
	copyHeaders(w.Header(), resp.Header)
	if enc == "" {
		w.Header().Del("Content-Encoding")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(out)
}

func rewriteStatsig(raw []byte, enc, contentType string) ([]byte, []string, error) {
	plain := raw
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "", "identity":
	case "gzip", "x-gzip":
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, nil, err
		}
		plain, err = io.ReadAll(zr)
		if err != nil {
			return nil, nil, err
		}
	default:
		return nil, nil, fmt.Errorf("不支持的回包压缩 %s", enc)
	}
	return rewriteBootstrapBody(plain, contentType)
}
