# Player Guide

This guide is written for everyday players who want to connect and play multiplayer games directly with friends over the internet without setting up router port forwarding or installing third-party virtual network drivers.

---

## Prerequisites

Before starting, ensure that:

1. Both you (the host) and your friend (the player) have downloaded the `playp2p` binary for your operating system (Windows or Linux).
2. The host has the game or game server running locally.

---

## Step-by-Step: Hosting a Game

### 1. Launch playp2p
Double-click `playp2p` (or run `./playp2p` in your terminal).
Your default web browser will open automatically displaying the local PlayP2P control panel at `http://127.0.0.1:38241`.

### 2. Enter Your Game Port
In the **Host Server** panel:
- In the **Local Game Port** field, enter the port your game is listening on.
  - Standard Minecraft Dedicated Server: `25565`
  - Terraria: `7777`
  - Minecraft "Open to LAN": Look at your in-game chat for the 5-digit port (e.g. `54321`) and enter that exact number.

### 3. Click "Create Room"
Click the **Create Room** button.
The application will announce your room on the decentralized BitTorrent network and display a 6-character room code (for example: `MINE-42`).

### 4. Send the Code to Your Friend
Copy the room code and send it to your friend via Discord, WhatsApp, or any chat app.

### 5. Keep the App Open
Leave `playp2p` running in the background while you play. Once your friend connects, the status card will update to **Connected** and show live ping and bandwidth statistics.

---

## Step-by-Step: Joining a Game

### 1. Launch playp2p
Double-click `playp2p` on your computer.

### 2. Enter the Room Code
In the **Join Game** panel:
- Paste or type the 6-character room code given to you by the host (e.g. `MINE-42`).
- The **Local Port** field defaults to `25565`. You can leave it as `25565`.

### 3. Click "Join Room"
Click the **Join Room** button.
PlayP2P will locate the host on the network and establish a direct connection within a few seconds. The status indicator will turn green and display **Connected**.

### 4. Connect in Your Game
Open your game client:
- In Minecraft: Go to **Multiplayer** -> **Direct Connection** (or Add Server).
- In the Server Address field, enter:
  ```
  127.0.0.1:25565
  ```
- Click **Join Server**. You are now playing directly connected to your friend's computer.

---

## Special Notes for Minecraft "Open to LAN"

When you pause Minecraft in singleplayer and click **Open to LAN**:
1. Minecraft selects a random port each time (for example, `Local game hosted on port 51234`).
2. **Host action**: You must enter that exact port (`51234`) into the **Local Game Port** field in PlayP2P before clicking Create Room.
3. **Player action**: Your friend still connects to `127.0.0.1:25565` in their Minecraft client (or whichever port is set in their PlayP2P Join panel). PlayP2P automatically bridges the ports across the tunnel.

---

## Troubleshooting for Players

### Windows Firewall Popup
When launching `playp2p` or hosting for the first time, Windows Defender Firewall may display an alert asking whether to allow access.
- Select **Private networks** (home network).
- Click **Allow access**.
- If you accidentally block it, go to Windows Settings -> Firewall & Network Protection -> Allow an app through firewall, and ensure `playp2p` is permitted on Private networks.

### "Room not found on DHT"
If the joiner sees a timeout error locating the room code:
1. Ensure the host clicked **Create Room** first and wait about 5 to 10 seconds for the code to propagate across the network.
2. Check that the room code was typed correctly (letters and numbers are case-insensitive).
3. If your internet service provider blocks UDP torrent traffic, switch to **Manual Token Mode** in the interface to exchange invite strings directly.

### "Port already in use"
If PlayP2P reports an error binding to port `25565` when joining:
- Another game instance or server is already running on that port.
- Change the **Local Port** in the Join panel to `25566` (or any free number), then in your game connect to `127.0.0.1:25566`.
