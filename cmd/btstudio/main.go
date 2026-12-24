package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/shmuky/BluetoothStudio/internal/bluetooth"
	"github.com/shmuky/BluetoothStudio/internal/obex"
	"github.com/shmuky/BluetoothStudio/internal/studio"
	"github.com/shmuky/BluetoothStudio/internal/updater"
	"github.com/shmuky/BluetoothStudio/internal/webui"
)

const defaultAddr = "127.0.0.1:17420"

func main() {
	if len(os.Args) < 2 {
		runDesktop(nil)
		return
	}

	switch os.Args[1] {
	case "ui", "serve":
		runDesktop(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Printf("Bluetooth Studio %s (%s)\n", updater.Version, updater.PlatformKey())
	case "agent-guide":
		fmt.Print(studio.AgentGuideText())
	case "status":
		cliGet("/api/status", os.Args[2:])
	case "defaults":
		b, _ := json.MarshalIndent(obex.DefaultSendConfig(), "", "  ")
		fmt.Println(string(b))
	case "adapter":
		runAdapterCLI(os.Args[2:])
	case "radio":
		runRadioCLI(os.Args[2:])
	case "radar":
		runRadarCLI(os.Args[2:])
	case "sweep":
		runSweepCLI(os.Args[2:])
	case "scan":
		runScanCLI(os.Args[2:])
	case "paired":
		cliGet("/api/devices/paired", os.Args[2:])
	case "pair":
		runPairCLI(os.Args[2:])
	case "unpair":
		runUnpairCLI(os.Args[2:])
	case "autopair":
		runAutoPairCLI(os.Args[2:])
	case "send":
		runSendCLI(os.Args[2:])
	case "receiver":
		runReceiverCLI(os.Args[2:])
	case "update":
		runUpdateCLI(os.Args[2:])
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`Bluetooth Studio — Dumb-Phone Bluetooth Classic & OBEX OPP Lab

Usage:
  btstudio                     Launch the desktop UI (default)
  btstudio serve [flags]       Run headless local server (--addr, --mock, --no-browser)
  btstudio version             Print version & platform
  btstudio agent-guide         Print concise IronHost AI agent control instructions

Agent & CLI Commands (live-synced to the visible desktop UI):
  btstudio status [--json]
  btstudio defaults
  btstudio adapter <info|rename|mode|recover> [flags]
  btstudio scan [--duration 8] [--actor ...] [--intent ...] [--json]
  btstudio paired [--json]
  btstudio pair --mac <MAC> [--pin 0000] [--mitm=false] [--auto-accept=true] [--trust=true]
  btstudio unpair --mac <MAC>
  btstudio autopair --code <6-digits> [--pin 0000] [--minutes 10] | --stop
  btstudio send --mac <MAC> (--file <path> | --preset <nokia_jpg|prompt_0b|text_1kb|bin_100kb|bin_1mb|bin_5mb>) [OBEX flags]
  btstudio receiver <start|stop>
  btstudio update <check|apply>`)
}

func runDesktop(args []string) {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	addr := fs.String("addr", envOr("BTSTUDIO_ADDR", defaultAddr), "Loopback HTTP listen address")
	dataDir := fs.String("data-dir", "", "State/experiments directory (default ~/.btstudio)")
	mock := fs.Bool("mock", os.Getenv("BTSTUDIO_MOCK") == "1", "Use simulated Nokia 3210 4G backend")
	noBrowser := fs.Bool("no-browser", len(os.Args) > 1 && os.Args[1] == "serve", "Do not launch desktop browser window")
	_ = fs.Parse(args)

	url := "http://" + *addr
	// Single-instance check: if already running, just open the window!
	if isServerHealthy(url) {
		if !*noBrowser {
			openAppWindow(url)
		}
		fmt.Printf("Bluetooth Studio is already running at %s\n", url)
		return
	}

	var backend bluetooth.Backend
	if *mock {
		backend = bluetooth.NewMockBackend()
	} else {
		backend = bluetooth.NewNativeBackend()
	}

	st := studio.New(backend, *dataDir)
	handler := st.NewHTTPHandler(webui.FS())

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to listen on %s: %v\n", *addr, err)
		os.Exit(1)
	}

	srv := &http.Server{Handler: handler}
	fmt.Printf("Bluetooth Studio %s (%s) listening on %s\n", updater.Version, backend.Name(), url)

	if !*noBrowser {
		go func() {
			time.Sleep(250 * time.Millisecond)
			openAppWindow(url)
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		_ = st.StopReceiver("system", "system", "Shutdown")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}
}

func runAdapterCLI(args []string) {
	if len(args) == 0 || args[0] == "info" {
		cliGet("/api/status", args)
		return
	}
	sub := args[0]
	fs := flag.NewFlagSet("adapter "+sub, flag.ExitOnError)
	actor := fs.String("actor", defaultActor(), "Actor name (e.g. ironhost-agent)")
	intent := fs.String("intent", "", "Plain-language intent shown in UI")
	name := fs.String("name", "", "Presented Bluetooth adapter name (Ubuntu/BlueZ live)")
	connectable := fs.Bool("connectable", true, "Enable connectable mode")
	discoverable := fs.Bool("discoverable", false, "Enable discoverable mode")
	_ = fs.Bool("json", true, "JSON output")
	_ = fs.Parse(args[1:])

	switch sub {
	case "rename":
		cliPost("/api/adapter/name", map[string]string{"name": *name}, *actor, *intent)
	case "mode":
		cliPost("/api/adapter/mode", map[string]bool{"connectable": *connectable, "discoverable": *discoverable}, *actor, *intent)
	case "recover":
		cliPost("/api/adapter/recover", map[string]string{}, *actor, *intent)
	default:
		fmt.Fprintf(os.Stderr, "Unknown adapter subcommand %q\n", sub)
		os.Exit(1)
	}
}

func runRadioCLI(args []string) {
	fs := flag.NewFlagSet("radio", flag.ExitOnError)
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Wake Bluetooth radio", "Plain-language intent")
	if len(args) > 0 && args[0] == "wake" {
		_ = fs.Parse(args[1:])
	} else {
		_ = fs.Parse(args)
	}
	cliPost("/api/radio/wake", map[string]string{}, *actor, *intent)
}

func runRadarCLI(args []string) {
	sub := "auto-find"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub = args[0]
		rest = args[1:]
	}
	fs := flag.NewFlagSet("radar "+sub, flag.ExitOnError)
	interval := fs.Int("interval", 12, "Radar scan interval in seconds")
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Run Bluetooth Classic radar", "Plain-language intent")
	_ = fs.Parse(rest)
	switch sub {
	case "start":
		cliPost("/api/radar/start", map[string]int{"interval_sec": *interval}, *actor, *intent)
	case "stop":
		cliPost("/api/radar/stop", map[string]string{}, *actor, *intent)
	case "auto-find":
		cliPost("/api/radar/auto-find", map[string]string{}, *actor, *intent)
	default:
		fmt.Fprintf(os.Stderr, "Unknown radar subcommand %q (use start|stop|auto-find)\n", sub)
		os.Exit(1)
	}
}

func runSweepCLI(args []string) {
	fs := flag.NewFlagSet("sweep", flag.ExitOnError)
	mac := fs.String("mac", "", "Target phone MAC address")
	suite := fs.String("suite", "chunk_matrix", "Sweep suite: chunk_matrix|filename_ladder|quirks_probe")
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Run automated dumb-phone limit-finder sweep", "Plain-language intent")
	_ = fs.Parse(args)
	cliPost("/api/sweep/run", map[string]string{"target_mac": *mac, "suite": *suite}, *actor, *intent)
}

func runScanCLI(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	dur := fs.Int("duration", 8, "Inquiry scan duration in seconds")
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Scan for nearby Bluetooth Classic phones", "Plain-language intent")
	_ = fs.Bool("json", true, "JSON output")
	_ = fs.Parse(args)
	cliPost("/api/devices/scan", map[string]int{"duration_sec": *dur}, *actor, *intent)
}

func runPairCLI(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	mac := fs.String("mac", "", "Target phone MAC address (AA:BB:CC:DD:EE:FF)")
	pin := fs.String("pin", "0000", "Legacy PIN (default 0000)")
	mitm := fs.Bool("mitm", false, "Require SSP MITM protection (btserver default: false)")
	autoAccept := fs.Bool("auto-accept", true, "Auto-accept SSP confirmation without OS popup")
	trust := fs.Bool("trust", true, "Mark device trusted (BlueZ)")
	timeout := fs.Int("timeout", 30, "Timeout in seconds")
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Pair Bluetooth Classic phone", "Plain-language intent")
	_ = fs.Bool("json", true, "JSON output")
	_ = fs.Parse(args)

	cliPost("/api/devices/pair", bluetooth.PairOptions{
		Address:     *mac,
		PIN:         *pin,
		RequireMITM: *mitm,
		AutoAccept:  *autoAccept,
		Trust:       *trust,
		TimeoutSec:  *timeout,
	}, *actor, *intent)
}

func runUnpairCLI(args []string) {
	fs := flag.NewFlagSet("unpair", flag.ExitOnError)
	mac := fs.String("mac", "", "Target MAC address")
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Remove Bluetooth pairing bond", "Plain-language intent")
	_ = fs.Bool("json", true, "JSON output")
	_ = fs.Parse(args)
	cliPost("/api/devices/unpair", map[string]string{"address": *mac}, *actor, *intent)
}

func runAutoPairCLI(args []string) {
	fs := flag.NewFlagSet("autopair", flag.ExitOnError)
	code := fs.String("code", "", "6-digit phone name to watch for")
	pin := fs.String("pin", "0000", "PIN fallback")
	minutes := fs.Int("minutes", 10, "Watch expiry in minutes")
	stop := fs.Bool("stop", false, "Stop active auto-pair watch")
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Run 6-digit auto-pair watcher", "Plain-language intent")
	_ = fs.Bool("json", true, "JSON output")
	_ = fs.Parse(args)
	if *stop {
		cliPost("/api/autopair/stop", map[string]string{}, *actor, *intent)
		return
	}
	cliPost("/api/autopair/start", map[string]interface{}{
		"code":    *code,
		"pin":     *pin,
		"minutes": *minutes,
	}, *actor, *intent)
}

func runSendCLI(args []string) {
	def := obex.DefaultSendConfig()
	fs := flag.NewFlagSet("send", flag.ExitOnError)
	mac := fs.String("mac", "", "Target phone MAC address")
	filePath := fs.String("file", "", "Path to local file to send")
	preset := fs.String("preset", "", "Synthetic preset: prompt_0b|text_1kb|nokia_jpg|bin_100kb|bin_1mb|bin_5mb|custom_bytes")
	synthBytes := fs.Int("bytes", 0, "Size in bytes for custom_bytes preset")
	method := fs.String("method", string(def.Method), "Send method: chunked_paced|single_shot_unpaced|single_packet_put_final|multi_file_session|prompt_only_probe")
	chunkSize := fs.Int("chunk-size", def.ChunkSize, "OBEX PUT chunk size in bytes (btserver default: 8192)")
	delayMs := fs.Int("delay-ms", def.InterChunkDelayMs, "Inter-chunk delay in ms (btserver default: 30)")
	preDelayMs := fs.Int("pre-delay-ms", def.PreSendDelayMs, "Pre-send settle delay in ms (btserver default: 2500)")
	localMaxPkt := fs.Int("local-max-packet", def.LocalMaxPacket, "Advertised local OBEX max packet (default: 8192)")
	nameOverride := fs.String("name-override", "", "Exact filename presented to phone in OBEX Name header")
	nameEnc := fs.String("name-encoding", string(def.NameEncoding), "Name header encoding: utf16be_bom|utf16be_no_bom|utf16be_no_nul|omit")
	includeLen := fs.Bool("include-length", def.IncludeLengthHeader, "Include OBEX Length (0xC3) header (btserver default: true)")
	typeHdr := fs.String("type-header", "", "Optional OBEX Type (0x42) MIME header")
	descHdr := fs.String("description-header", "", "Optional OBEX Description (0x05) header")
	sendDisc := fs.Bool("send-disconnect", def.SendDisconnect, "Send OBEX DISCONNECT at end")
	multiCount := fs.Int("multi-count", 1, "File count for multi_file_session")
	channel := fs.Int("channel", 0, "Explicit RFCOMM channel (0 = auto SDP OPP lookup)")
	retries := fs.Int("retries", 1, "Retry attempts (btserver production: 6)")
	label := fs.String("label", "", "Experiment label")
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Run OBEX OPP file transfer experiment", "Plain-language intent")
	_ = fs.Bool("json", true, "JSON output")
	_ = fs.Parse(args)

	cfg := def
	cfg.Method = obex.SendMethod(*method)
	cfg.ChunkSize = *chunkSize
	cfg.InterChunkDelayMs = *delayMs
	cfg.PreSendDelayMs = *preDelayMs
	cfg.LocalMaxPacket = *localMaxPkt
	cfg.NameOverride = *nameOverride
	cfg.NameEncoding = obex.NameEncoding(*nameEnc)
	cfg.IncludeLengthHeader = *includeLen
	cfg.TypeHeader = *typeHdr
	cfg.DescriptionHeader = *descHdr
	cfg.SendDisconnect = *sendDisc
	cfg.MultiFileCount = *multiCount
	cfg.RFCOMMChannel = *channel
	cfg.MaxRetries = *retries

	req := studio.SendRequest{
		TargetMAC:       *mac,
		FilePath:        *filePath,
		SyntheticPreset: *preset,
		SyntheticBytes:  *synthBytes,
		Config:          &cfg,
		Label:           *label,
		Actor:           *actor,
		Source:          "cli",
		Intent:          *intent,
	}
	cliPost("/api/transfer/send", req, *actor, *intent)
}

func runReceiverCLI(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: btstudio receiver <start|stop>")
		os.Exit(1)
	}
	fs := flag.NewFlagSet("receiver", flag.ExitOnError)
	actor := fs.String("actor", defaultActor(), "Actor name")
	intent := fs.String("intent", "Toggle OBEX OPP inbound receiver", "Plain-language intent")
	_ = fs.Parse(args[1:])
	if args[0] == "start" {
		cliPost("/api/receiver/start", map[string]string{}, *actor, *intent)
	} else {
		cliPost("/api/receiver/stop", map[string]string{}, *actor, *intent)
	}
}

func runUpdateCLI(args []string) {
	sub := "check"
	if len(args) > 0 {
		sub = args[0]
	}
	u := updater.New()
	if sub == "apply" {
		res, err := u.Apply(context.Background())
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	res := u.Check(context.Background())
	out, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(out))
}

func baseURL() string {
	return "http://" + envOr("BTSTUDIO_ADDR", defaultAddr)
}

func cliGet(path string, _ []string) {
	resp, err := http.Get(baseURL() + path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Bluetooth Studio is not running at %s (%v). Start it with `btstudio` or `btstudio serve`.\n", baseURL(), err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Println(prettyJSON(body))
	if resp.StatusCode >= 400 {
		os.Exit(1)
	}
}

func cliPost(path string, payload interface{}, actor, intent string) {
	raw, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, baseURL()+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-BTStudio-Actor", actor)
	req.Header.Set("X-BTStudio-Source", "cli")
	req.Header.Set("X-BTStudio-Intent", intent)

	client := &http.Client{Timeout: 35 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Bluetooth Studio is not running at %s (%v). Start it with `btstudio` or `btstudio serve`.\n", baseURL(), err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	fmt.Println(prettyJSON(body))
	if resp.StatusCode >= 400 {
		os.Exit(1)
	}
}

func isServerHealthy(url string) bool {
	c := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := c.Get(url + "/health")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func defaultActor() string {
	if v := strings.TrimSpace(os.Getenv("BTSTUDIO_ACTOR")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("IRONHOST_AGENT")); v != "" {
		return v
	}
	return "ironhost-agent"
}

func envOr(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}

func prettyJSON(b []byte) string {
	var buf bytes.Buffer
	if json.Indent(&buf, b, "", "  ") == nil {
		return buf.String()
	}
	return string(b)
}
