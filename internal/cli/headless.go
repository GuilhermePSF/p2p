package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"playp2p/internal/dht"
	"playp2p/internal/logger"
	"playp2p/internal/p2p"
)

// Options holds CLI configuration for headless mode.
type Options struct {
	Host        bool
	Join        bool
	GamePort    int
	LocalPort   int
	OfferToken  string
	AnswerToken string
	RoomCode    string
}

// Run executes the headless CLI workflow.
func Run(ctx context.Context, opts Options, log *logger.Logger) {
	log.Subscribe(func(entry logger.LogEntry) {
		fmt.Printf("%s [%s] %s\n", entry.Timestamp.Format("15:04:05"), entry.Level, entry.Message)
	})

	if opts.Host {
		runHost(ctx, opts, log)
	} else if opts.Join {
		runJoin(ctx, opts, log)
	} else {
		fmt.Fprintln(os.Stderr, "Specify either --host or --join with --headless")
		fmt.Fprintln(os.Stderr, "Examples:")
		fmt.Fprintln(os.Stderr, "  playp2p --host --room CRAFT-89 --game-port 25565")
		fmt.Fprintln(os.Stderr, "  playp2p --join --room CRAFT-89 --local-port 25565")
		os.Exit(1)
	}
}

func runHost(ctx context.Context, opts Options, log *logger.Logger) {
	fmt.Printf("Initializing Host for local game on port %d...\n", opts.GamePort)
	hp := p2p.NewHostPeer(p2p.HostConfig{GamePort: opts.GamePort, Logger: log})
	defer hp.Close()

	token, err := hp.Init(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to init host: %v\n", err)
		os.Exit(1)
	}

	roomCode := opts.RoomCode

	// Prompt for signaling mode if neither room code nor answer token was specified
	if roomCode == "" && opts.AnswerToken == "" {
		fmt.Println("\nChoose signaling mode:")
		fmt.Println("  [1] Automatic Room Code (BitTorrent DHT - zero-copy)")
		fmt.Println("  [2] Manual Token (Air-gapped copy/paste)")
		sel, _ := promptToken(ctx, "Selection [1/2, default 1]: ", "")
		if sel == "" || sel == "1" {
			roomCode = dht.GenerateRandomRoomCode()
		}
	}

	if roomCode != "" {
		roomCode = strings.ToUpper(strings.TrimSpace(roomCode))
		dhtSignaler, err := dht.NewRoomSignaler(log)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to start BitTorrent DHT: %v\n", err)
			os.Exit(1)
		}
		defer dhtSignaler.Close()

		fmt.Println("\n================== BITTORRENT DHT ROOM ==================")
		fmt.Printf("ROOM CODE: %s\n", roomCode)
		fmt.Println("=========================================================")
		if err := clipboard.WriteAll(roomCode); err == nil {
			fmt.Println("(Room code copied to clipboard)")
		}
		fmt.Println("\nShare this room code with your friends.")
		fmt.Println("Announcing room on BitTorrent DHT and waiting for player...")

		if err := dhtSignaler.PublishOffer(ctx, roomCode, token); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to publish offer to DHT: %v\n", err)
			os.Exit(1)
		}

		ans, err := dhtSignaler.WaitForAnswer(ctx, roomCode)
		if err != nil {
			fmt.Println("\nAborted.")
			return
		}
		if err := hp.ConnectRemoteAnswer(ans); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to connect answer from DHT: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[OK] Player joined! P2P tunnel established.")
		printHeadlessLoop(ctx, hp.Stats())
		return
	}

	// Manual Token Mode
	fmt.Println("\n================== HOST INVITE CODE ==================")
	fmt.Println(token)
	fmt.Println("======================================================")
	if err := clipboard.WriteAll(token); err == nil {
		fmt.Println("(Invite code copied to clipboard)")
	}
	fmt.Println("\nShare this code with the player.")

	if opts.AnswerToken == "" {
		for {
			ans, err := promptToken(ctx, "\nPaste player's ANSWER code and press [Enter]: ", "P2P-ANSWER-")
			if err != nil {
				fmt.Println("\nAborted.")
				return
			}
			if err := hp.ConnectRemoteAnswer(ans); err != nil {
				fmt.Fprintf(os.Stderr, "Error applying answer: %v\nPlease try again.\n", err)
				continue
			}
			fmt.Println("[OK] Remote answer applied! Establishing P2P tunnel...")
			break
		}
	} else {
		if err := hp.ConnectRemoteAnswer(opts.AnswerToken); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to connect answer from flag: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[OK] Remote answer applied from flag! Establishing P2P tunnel...")
	}

	printHeadlessLoop(ctx, hp.Stats())
}

func runJoin(ctx context.Context, opts Options, log *logger.Logger) {
	roomCode := opts.RoomCode

	if roomCode == "" && opts.OfferToken == "" {
		fmt.Println("\nChoose signaling mode:")
		fmt.Println("  [1] Room Code (BitTorrent DHT - zero-copy)")
		fmt.Println("  [2] Manual Token (Air-gapped copy/paste)")
		sel, _ := promptToken(ctx, "Selection [1/2, default 1]: ", "")
		if sel == "" || sel == "1" {
			roomCode, _ = promptToken(ctx, "Enter Room Code (e.g. CRAFT-8910): ", "")
		}
	}

	if roomCode != "" {
		roomCode = strings.ToUpper(strings.TrimSpace(roomCode))
		dhtSignaler, err := dht.NewRoomSignaler(log)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to start BitTorrent DHT: %v\n", err)
			os.Exit(1)
		}
		defer dhtSignaler.Close()

		fmt.Println("\n================== BITTORRENT DHT ROOM ==================")
		fmt.Printf("SEARCHING ROOM: %s\n", roomCode)
		fmt.Println("=========================================================")
		fmt.Println("Locating host offer on BitTorrent DHT...")

		offer, err := dhtSignaler.GetOffer(ctx, roomCode)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to get offer from DHT: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("\nOffer found! Initializing Join on 127.0.0.1:%d...\n", opts.LocalPort)
		cp := p2p.NewClientPeer(p2p.ClientConfig{LocalPort: opts.LocalPort, OfferToken: offer, Logger: log})
		defer cp.Close()

		token, err := cp.Init(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to init join: %v\n", err)
			os.Exit(1)
		}

		if err := dhtSignaler.PublishAnswer(ctx, roomCode, token); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to publish answer to DHT: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("\n================== JOINED ROOM ==================")
		fmt.Printf("CONNECTED TO ROOM: %s\n", roomCode)
		fmt.Println("=================================================")
		fmt.Printf("Local loopback listener ready on 127.0.0.1:%d\n", opts.LocalPort)
		fmt.Printf("Point your game client to 127.0.0.1:%d\n\n", opts.LocalPort)

		printHeadlessLoop(ctx, cp.Stats())
		return
	}

	// Manual Token Mode
	offerToken := opts.OfferToken
	if offerToken == "" {
		var err error
		offerToken, err = promptToken(ctx, "Paste Host's INVITE code and press [Enter]: ", "P2P-OFFER-")
		if err != nil {
			fmt.Println("\nAborted.")
			return
		}
	}

	fmt.Printf("\nInitializing Join on localhost:%d...\n", opts.LocalPort)
	cp := p2p.NewClientPeer(p2p.ClientConfig{LocalPort: opts.LocalPort, OfferToken: offerToken, Logger: log})
	defer cp.Close()

	token, err := cp.Init(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to init join: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n================== JOIN ANSWER CODE ==================")
	fmt.Println(token)
	fmt.Println("======================================================")
	if err := clipboard.WriteAll(token); err == nil {
		fmt.Println("(Answer code copied to clipboard)")
	}
	fmt.Println("\nSend this ANSWER code back to the Host.")
	fmt.Printf("Local loopback listener ready on 127.0.0.1:%d\n", opts.LocalPort)
	fmt.Printf("Point your game client to localhost:%d\n\n", opts.LocalPort)

	printHeadlessLoop(ctx, cp.Stats())
}

func promptToken(ctx context.Context, promptText, prefix string) (string, error) {
	fmt.Print(promptText)

	type inputResult struct {
		text string
		err  error
	}

	resultChan := make(chan inputResult, 1)

	go func() {
		reader := bufio.NewReader(os.Stdin)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				resultChan <- inputResult{err: err}
				return
			}
			line = strings.TrimSpace(line)
			if line != "" {
				resultChan <- inputResult{text: line}
				return
			}
		}
	}()

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case res := <-resultChan:
		if res.err != nil {
			return "", res.err
		}
		if prefix != "" && !strings.HasPrefix(res.text, prefix) {
			fmt.Printf("Note: Code does not start with %q. Attempting connection anyway...\n", prefix)
		}
		return res.text, nil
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
