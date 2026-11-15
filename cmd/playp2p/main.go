package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"playp2p/internal/cli"
	"playp2p/internal/gui"
	"playp2p/internal/logger"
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
	roomCode := flag.String("room", "", "Room code for automated BitTorrent DHT signaling (e.g. CRAFT-89)")

	flag.Parse()

	log := logger.DefaultLogger

	// Mode 1: Terminal UI
	if *tuiMode {
		runTUI()
		return
	}

	// Mode 2: Headless CLI
	if *headlessMode || *isHost || *isJoin {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()

		cli.Run(ctx, cli.Options{
			Host:        *isHost,
			Join:        *isJoin,
			GamePort:    *gamePort,
			LocalPort:   *localPort,
			OfferToken:  *offerToken,
			AnswerToken: *answerToken,
			RoomCode:    *roomCode,
		}, log)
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
		// Fallback to dynamic port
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
