# ⚡ PlayP2P Documentation

Bem-vindo à documentação oficial do **PlayP2P** — uma ponte de túnel ponto a ponto (P2P) de altíssimo desempenho desenvolvida em **Go puro** com **Pion WebRTC v4**.

O PlayP2P foi projetado para permitir que amigos joguem jogos multiplayer baseados em TCP (como **Minecraft Java Edition**, **Terraria**, **Palworld** e servidores dedicados) juntos pela internet **sem precisar de servidores centrais, sem serviços de túnel pagos e sem privilégios de administrador**.

---

## 🎯 Por que o PlayP2P existe?

Jogar jogos com servidores locais (como a função *"Abrir para LAN"* do Minecraft) com amigos pela internet sempre foi um problema:

1. **Port Forwarding tradicional:** Exige entrar no roteador de casa e abrir portas. É inseguro, complexo e **não funciona se sua operadora usar CGNAT** (Carrier-Grade NAT).
2. **Serviços de túnel tradicionais (ngrok / playit.gg):**
    * O tráfego faz um desvio gigante até servidores de terceiros na nuvem, aumentando o ping em 60ms ~ 150ms.
    * Impõem limites rígidos de banda e conexões simultâneas nas contas gratuitas.
3. **Mods proprietários (como Essential Mod):**
    * São de código fechado, embutem cosméticos, moedas virtuais e telemetria.
    * São exclusivos do Minecraft e quebram frequentemente com atualizações do jogo ou conflitos de mods.
4. **VPNs Mesh (Tailscale / ZeroTier):**
    * Exigem criação de contas, instalação de adaptadores virtuais de rede no sistema operacional e permissões de Administrador (`sudo`/root).

O **PlayP2P resolve todos esses problemas** ao conectar os dois computadores **diretamente um ao outro (P2P)** usando tecnologia WebRTC, rodando como um executável portátil leve que não requer instalação.

---

## 🌟 Principais Recursos

* **Túnel Direto via UDP Hole Punching:** Dados trafegam pelo menor caminho físico entre os dois jogadores, entregando a **menor latência (ping) possível**.
* **Zero Servidores Centrais:** Utiliza servidores STUN públicos e neutros (Google / Cloudflare) exclusivamente para autodescoberta de IP público. Nenhum dado do seu jogo passa por terceiros.
* **Máxima Performance Gamer:**
    * **`TCP_NODELAY` ativado:** Remove o buffer do algoritmo de Nagle, enviando pacotes instantaneamente sem atraso artificial de 40–200ms.
    * **Zero Alocações de Heap (`sync.Pool`):** Reutiliza buffers de memória de 32 KB, mantendo o Garbage Collector do Go abaixo de 0.05 ms.
    * **Multiplexação por DataChannels:** Suporta múltiplas conexões simultâneas (consulta de ping da lista de servidores + login de jogadores) sem bloqueio de fila.
* **Tokens Compactos de Convite:** O SDP do WebRTC é comprimido com `zlib` em uma string curta URL-safe (`P2P-OFFER-...` e `P2P-ANSWER-...`), facilitando o envio no Discord ou WhatsApp.
* **Três Modos de Uso Flexíveis:**
    1. **Desktop GUI Window (Padrão):** Interface gráfica moderna dark-mode que abre como janela nativa.
    2. **Terminal UI (`--tui`):** Interface completa em terminal construída com Charm Bubbletea.
    3. **Headless CLI (`--headless`):** Modo para automação em servidores dedicados Linux.

---

## 🚀 Próximos Passos

* [Como Funciona a Arquitetura P2P](architecture.md)
* [Engenharia de Performance e Latência](performance.md)
* [Comparativo com Outras Soluções](comparison.md)
* [Guia de Início Rápido](guides/quickstart.md)
