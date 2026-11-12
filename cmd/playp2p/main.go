package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/gui"
	"playp2p/internal/logger"
	"playp2p/internal/p2p"
	"playp2p/internal/tui"
)

func main() {
	tuiMode := flag.Bool("tui", false, "Run in interactive Terminal UI (TUI) mode")
	headlessMode := flag.Bool("headless", false, "Run in headless CLI mode without any UI")
	noBrowser := flag.Bool("no-browser", false, "Start GUI server without opening default browser")
	guiPort := flag.Int("gui-port", 38241, "Local port for the desktop GUI server")

	// Headless CLI flags
	isHost := flag.Bool("host", false, "Headless: run as Host (Server)")
	isJoin := flag.Bool("join", false, "Headless: run as Join (Player)")
	gamePort := flag.Int("game-port", 25565, "Host: local game server port")
	localPort := flag.Int("local-port", 25565, "Join: local loopback listener port")
	offerToken := flag.String("offer", "", "Join: Host offer token (P2P-OFFER-...)")
	answerToken := flag.String("answer", "", "Host: Player answer token (P2P-ANSWER-...)")

	flag.Parse()

	log := logger.DefaultLogger

	// Mode 1: Terminal UI
	if *tuiMode {
		runTUI()
		return
	}

	// Mode 2: Headless CLI
	if *headlessMode || *isHost || *isJoin {
		runHeadless(*isHost, *isJoin, *gamePort, *localPort, *offerToken, *answerToken, log)
		return
	}

	// Mode 3: Default Desktop GUI
	runGUI(*guiPort, *noBrowser, log)
}

func runGUI(port int, noBrowser bool, log *logger.Logger) {
	fmt.Println("Starting PlayP2P Web GUI...")

	server := gui.NewServer(log)
	url, err := server.Start(port)
	if err != nil {
		// Fallback to random port
		url, err = server.Start(0)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to start GUI server: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Printf("GUI server listening on: %s\n", url)

	if !noBrowser {
		if err := gui.OpenBrowser(url); err != nil {
			fmt.Printf("Could not open browser automatically (%v). Please open %s\n", err, url)
		}
	}

	fmt.Println("Press Ctrl+C to stop.")

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	<-ctx.Done()

	fmt.Println("\nShutting down PlayP2P GUI...")
	server.Stop()
}

func runTUI() {
	app := tui.NewApp()
	p := tea.NewProgram(app, tea.WithAltScreen())
	app.SetProgram(p)

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
}

func runHeadless(isHost, isJoin bool, gamePort, localPort int, offerToken, answerToken string, log *logger.Logger) {
	log.Subscribe(func(entry logger.LogEntry) {
		fmt.Printf("%s [%s] %s\n", entry.Timestamp.Format("15:04:05"), entry.Level, entry.Message)
	})

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if isHost {
		fmt.Printf("Initializing Headless Host for local game on port %d...\n", gamePort)
		hp := p2p.NewHostPeer(p2p.HostConfig{GamePort: gamePort, Logger: log})
		defer hp.Close()

		token, err := hp.Init(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to init host: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("\n================ HOST INVITE CODE ================")
		fmt.Println(token)
		fmt.Println("==================================================")
		fmt.Println("Share this code with your friend. When they send you the ANSWER code, pass it with --answer.")

		if answerToken != "" {
			if err := hp.ConnectRemoteAnswer(answerToken); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to connect answer: %v\n", err)
				os.Exit(1)
			}
		}

		printHeadlessLoop(ctx, hp.Stats())

	} else if isJoin {
		if offerToken == "" {
			fmt.Fprintln(os.Stderr, "Error: --offer <token> is required in join mode")
			os.Exit(1)
		}

		fmt.Printf("Initializing Headless Join on localhost:%d...\n", localPort)
		cp := p2p.NewClientPeer(p2p.ClientConfig{LocalPort: localPort, OfferToken: offerToken, Logger: log})
		defer cp.Close()

		token, err := cp.Init(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to init join: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("\n================ JOIN ANSWER CODE ================")
		fmt.Println(token)
		fmt.Println("==================================================")
		fmt.Println("Send this ANSWER code back to the Host.")
		fmt.Printf("Connect your game client to localhost:%d\n\n", localPort)

		printHeadlessLoop(ctx, cp.Stats())
	} else {
		fmt.Fprintln(os.Stderr, "Specify either --host or --join with --headless")
		os.Exit(1)
	}
}

func printHeadlessLoop(ctx context.Context, stats *p2p.StatsTracker) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Println("\nStopping P2P tunnel...")
			return
		case <-ticker.C:
			stats.Tick()
			snap := stats.Snapshot()
			fmt.Printf("[P2P Status: %s] Ping: %dms | Active Conns: %d | Up: %s (%s) | Down: %s (%s)\n",
				snap.Status, snap.PingMs, snap.ActiveConns,
				p2p.FormatBytes(snap.UpstreamBytes), p2p.FormatRate(snap.UpstreamRate),
				p2p.FormatBytes(snap.DownstreamBytes), p2p.FormatRate(snap.DownstreamRate),
			)
		}
	}
}
