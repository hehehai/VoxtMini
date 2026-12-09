package ctlbridge

// Offline standby loop for `voxtmini-ctl mcp` when VoxtMini is not running:
// answers passive MCP handshake, discovery, and health-check probes locally
// from run/mcp.json without relaunching a closed VoxtMini, and starts
// VoxtMini on demand only for a live request (such as tools/call), first
// checking that any moved data folder in location.json is mounted.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"time"
)

var (
	errLineTooLong           = errors.New("ctlbridge: line too long")
	initProtocolVersions     = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}
	discoverProtocolVersions = []string{"2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}
)

const (
	defaultInitVersion = "2025-11-25"
	replayReadTimeout  = 15 * time.Second
)

func newLineReader(r io.Reader) *bufio.Reader {
	return bufio.NewReaderSize(r, 64<<10)
}

// readLine reads one '\n'-terminated line from br up to limit bytes,
// leaving any subsequent bytes buffered in br for seamless handoff.
func readLine(br *bufio.Reader, limit int) ([]byte, error) {
	var out []byte
	for {
		frag, err := br.ReadSlice('\n')
		if len(out)+len(frag) > limit {
			return nil, errLineTooLong
		}
		out = append(out, frag...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return out, err
		}
	}
}

func hasRequestID(id json.RawMessage) bool {
	t := bytes.TrimSpace(id)
	return len(t) > 0 && !bytes.Equal(t, []byte("null"))
}

func writeRPCResult(out io.Writer, id json.RawMessage, result any) {
	if b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result}); err == nil {
		_, _ = out.Write(append(b, '\n'))
	}
}

func writeRPCError(out io.Writer, id json.RawMessage, message string) {
	b, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": -32603, "message": message},
	})
	if err == nil {
		_, _ = out.Write(append(b, '\n'))
	}
}

type offlineSession struct {
	discoverLine   []byte
	initLine       []byte
	sawInitialized bool
}

type serverInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version"`
}

func offlineCapabilities() map[string]any {
	return map[string]any{
		"tools": map[string]any{"listChanged": true},
	}
}

func negotiateInitVersion(requested string) string {
	if slices.Contains(initProtocolVersions, requested) {
		return requested
	}
	return defaultInitVersion
}

func toolsJSON(raw json.RawMessage) json.RawMessage {
	t := bytes.TrimSpace(raw)
	if len(t) > 0 && t[0] == '[' && json.Valid(t) {
		return t
	}
	return json.RawMessage("[]")
}

// runOffline answers passive MCP requests while VoxtMini is closed and
// upgrades transparently to a live Unix socket on the first request that
// actually requires VoxtMini.
func runOffline(o BridgeOptions, path string) int {
	br := newLineReader(o.In)
	var hs offlineSession
	for {
		line, rerr := readLine(br, maxLine)
		if errors.Is(rerr, errLineTooLong) {
			return 4
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			if code, done := handleOfflineLine(o, path, br, &hs, trimmed); done {
				return code
			}
		}
		if rerr != nil {
			return 0
		}
	}
}

func handleOfflineLine(o BridgeOptions, path string, br *bufio.Reader, hs *offlineSession, trimmed []byte) (int, bool) {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(trimmed, &req) != nil {
		return 0, false
	}
	if !hasRequestID(req.ID) {
		if req.Method == "notifications/initialized" {
			hs.sawInitialized = true
		}
		return 0, false
	}
	if req.Method == "" {
		return 0, false
	}
	st := ReadState(o.Home)
	if !st.MCP {
		writeRPCError(o.Out, req.ID, ErrMCPOff.Error())
		return 3, true
	}
	if answerPassive(o.Out, req.ID, req.Method, req.Params, trimmed, st, hs) {
		return 0, false
	}
	return upgradeLive(o, path, br, hs, req.ID, trimmed)
}

func answerPassive(out io.Writer, id json.RawMessage, method string, params json.RawMessage, raw []byte, st State, hs *offlineSession) bool {
	info := serverInfo{Name: "voxtmini", Title: "VoxtMini", Version: st.Version}
	switch method {
	case "initialize":
		hs.initLine = bytes.Clone(raw)
		hs.discoverLine = nil
		hs.sawInitialized = false
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(params, &p)
		writeRPCResult(out, id, struct {
			ProtocolVersion string         `json:"protocolVersion"`
			Capabilities    map[string]any `json:"capabilities"`
			ServerInfo      serverInfo     `json:"serverInfo"`
			Instructions    string         `json:"instructions,omitempty"`
		}{
			ProtocolVersion: negotiateInitVersion(p.ProtocolVersion),
			Capabilities:    offlineCapabilities(),
			ServerInfo:      info,
			Instructions:    st.Instructions,
		})
		return true
	case "server/discover":
		hs.discoverLine = bytes.Clone(raw)
		hs.initLine = nil
		hs.sawInitialized = false
		writeRPCResult(out, id, struct {
			ResultType        string         `json:"resultType"`
			Meta              map[string]any `json:"_meta"`
			TTLMs             int            `json:"ttlMs"`
			CacheScope        string         `json:"cacheScope"`
			SupportedVersions []string       `json:"supportedVersions"`
			Capabilities      map[string]any `json:"capabilities"`
			Instructions      string         `json:"instructions,omitempty"`
		}{
			ResultType:        "complete",
			Meta:              map[string]any{"io.modelcontextprotocol/serverInfo": info},
			TTLMs:             0,
			CacheScope:        "public",
			SupportedVersions: discoverProtocolVersions,
			Capabilities:      offlineCapabilities(),
			Instructions:      st.Instructions,
		})
		return true
	case "ping", "logging/setLevel":
		writeRPCResult(out, id, struct{}{})
		return true
	case "tools/list":
		writeRPCResult(out, id, map[string]any{"tools": toolsJSON(st.Tools)})
		return true
	case "resources/list":
		writeRPCResult(out, id, map[string]any{"resources": []struct{}{}})
		return true
	case "resources/templates/list":
		writeRPCResult(out, id, map[string]any{"resourceTemplates": []struct{}{}})
		return true
	case "prompts/list":
		writeRPCResult(out, id, map[string]any{"prompts": []struct{}{}})
		return true
	default:
		return false
	}
}

// upgradeLive dials VoxtMini (starting it if needed and safe to launch),
// replays any offline handshake so VoxtMini records the real client identity,
// forwards the triggering request, and hands off to bidirectional proxying.
func upgradeLive(o BridgeOptions, path string, br *bufio.Reader, hs *offlineSession, reqID json.RawMessage, reqLine []byte) (int, bool) {
	conn, err := net.Dial("unix", path)
	if err != nil {
		if !ReadState(o.Home).MCP {
			writeRPCError(o.Out, reqID, ErrMCPOff.Error())
			return 3, true
		}
		if err := checkDataFolder(o.Home); err != nil {
			writeRPCError(o.Out, reqID, err.Error())
			return 0, false
		}
		conn, err = startAndDial(o.Launch, o.Wait, path)
		if err != nil {
			writeRPCError(o.Out, reqID, err.Error())
			return 0, false
		}
	}
	if _, err := conn.Write([]byte(Hello + "\n")); err != nil {
		_ = conn.Close()
		writeRPCError(o.Out, reqID, err.Error())
		return 0, false
	}
	connReader := newLineReader(conn)
	if refused, err := replayHandshake(conn, connReader, hs); err != nil {
		_ = conn.Close()
		writeRPCError(o.Out, reqID, err.Error())
		return 0, false
	} else if refused != "" {
		_ = conn.Close()
		writeRPCError(o.Out, reqID, refused)
		return 0, false
	}
	if _, err := conn.Write(append(bytes.Clone(reqLine), '\n')); err != nil {
		_ = conn.Close()
		writeRPCError(o.Out, reqID, err.Error())
		return 0, false
	}
	defer conn.Close()
	proxy(conn, connReader, br, o.Out)
	return 0, true
}

func replayHandshake(conn net.Conn, connReader *bufio.Reader, hs *offlineSession) (string, error) {
	replayReq := func(line []byte) (string, error) {
		if _, err := conn.Write(append(bytes.Clone(line), '\n')); err != nil {
			return "", err
		}
		_ = conn.SetReadDeadline(time.Now().Add(replayReadTimeout))
		respLine, err := readLine(connReader, maxLine)
		_ = conn.SetReadDeadline(time.Time{})
		if err != nil {
			return "", err
		}
		var resp struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(respLine, &resp) == nil && resp.Error != nil && resp.Error.Message != "" {
			return resp.Error.Message, nil
		}
		return "", nil
	}
	if len(hs.discoverLine) > 0 {
		if msg, err := replayReq(hs.discoverLine); err != nil || msg != "" {
			return msg, err
		}
	}
	if len(hs.initLine) > 0 {
		if msg, err := replayReq(hs.initLine); err != nil || msg != "" {
			return msg, err
		}
		if hs.sawInitialized {
			if _, err := conn.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")); err != nil {
				return "", err
			}
		}
	}
	return "", nil
}

// checkDataFolder checks location.json in home (written by Settings → Storage)
// before launching VoxtMini. If the user moved the data folder to an external
// drive that is currently disconnected (or location.json is unreadable), do
// not launch VoxtMini.app just to pop up the fatal missing-library dialog.
func checkDataFolder(home string) error {
	if home == "" {
		return nil
	}
	p := filepath.Join(home, "location.json")
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("VoxtMini's data folder configuration (%s) cannot be read: %v", p, err)
	}
	var loc struct {
		Dir string `json:"dir"`
	}
	if err := json.Unmarshal(b, &loc); err != nil {
		return fmt.Errorf("VoxtMini's data folder configuration (%s) cannot be read: %v", p, err)
	}
	if loc.Dir == "" {
		return nil
	}
	fi, err := os.Stat(loc.Dir)
	if err != nil || !fi.IsDir() {
		return fmt.Errorf("VoxtMini's data folder (%s) is not available: connect its drive and open VoxtMini, then try again", loc.Dir)
	}
	return nil
}
