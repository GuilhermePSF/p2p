# 🤖 Modo Servidor (Headless CLI)

O modo headless foi projetado para servidores dedicados, ambientes sem interface gráfica (como servidores Linux VPS), scripts de inicialização automática ou integrações CI/CD.

---

## Criando uma Sala no Modo Headless (Host)

Para hospedar um servidor de jogo na porta `25565` sem interface:

```bash
./bin/playp2p --headless --host --game-port 25565
```

O PlayP2P imprimirá o token de convite no terminal:

```
Initializing Headless Host for local game on port 25565...
Gathering STUN & local ICE candidates...
ICE candidate gathering complete.

================ HOST INVITE CODE ================
P2P-OFFER-eNrMl01v...
==================================================
```

Você pode conectar a resposta do cliente diretamente via linha de comando com `--answer`:

```bash
./bin/playp2p --headless --host --game-port 25565 --answer "P2P-ANSWER-..."
```

---

## Conectando a uma Sala no Modo Headless (Player)

Para conectar um cliente ao host através do token recebido:

```bash
./bin/playp2p --headless --join --local-port 25565 --offer "P2P-OFFER-..."
```

O comando imprimirá o código de resposta que deve ser passado de volta ao host:

```
================ JOIN ANSWER CODE ================
P2P-ANSWER-eNrMl...
==================================================
Connect your game client to localhost:25565
```

---

## Saída de Telemetria no Console

No modo headless, o PlayP2P imprime relatórios de estatísticas no console a cada 3 segundos:

```
[P2P Status: connected] Ping: 12ms | Active Conns: 1 | Up: 2.45 MB (120 KB/s) | Down: 18.2 MB (840 KB/s)
```
