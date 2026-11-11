# 🏗️ Arquitetura P2P

O PlayP2P conecta dois computadores diretamente através de firewalls e roteadores residenciais usando **WebRTC (Web Real-Time Communication)**, o mesmo padrão de rede que alimenta chamadas de voz e vídeo peer-to-peer de alta performance (como no Discord e Google Meet).

---

## 1. O Desafio do NAT Residencial

Na maioria das conexões residenciais com IPv4, os computadores não possuem um endereço IP público próprio. Eles estão atrás de um **NAT (Network Address Translation)** no roteador da casa (ou de um **CGNAT** da operadora).

```
[Host PC] -> [Roteador / NAT Casa 1] ---( Internet )--- [Roteador / NAT Casa 2] <- [Player PC]
```

* Roteadores bloqueiam qualquer pacote que venha da internet sem que uma conexão prévia de saída tenha sido iniciada por dentro.
* Isso significa que o Jogador 2 não pode simplesmente digitar o IP do Jogador 1 e conectar.

---

## 2. A Solução: UDP Hole Punching via STUN

O PlayP2P resolve isso através do processo de **Hole Punching** (abertura mútua de portas) usando o protocolo **ICE (Interactive Connectivity Establishment)**:

```mermaid
sequenceDiagram
    autonumber
    actor Host as Host (Criador da Sala)
    participant STUN as STUN Público (Google/Cloudflare)
    actor Player as Player (Quem vai entrar)

    Note over Host,Player: 1. Descoberta de IP Público via STUN
    Host->>STUN: "Qual é o meu IP público e porta externa?"
    STUN-->>Host: "Você é 189.40.X.Y:54321"
    Player->>STUN: "Qual é o meu IP público e porta externa?"
    STUN-->>Player: "Você é 201.82.A.B:61234"

    Note over Host,Player: 2. Troca de Tokens (Sinalização Offline)
    Host->>Player: Envia Oferta (P2P-OFFER-...) via Discord/WhatsApp
    Player->>Host: Envia Resposta (P2P-ANSWER-...)

    Note over Host,Player: 3. UDP Hole Punching Simultâneo
    Host->>Player: Envia pacotes UDP para 201.82.A.B:61234
    Player->>Host: Envia pacotes UDP para 189.40.X.Y:54321
    Note over Host,Player: Os roteadores abrem a porta mútua! Conexão P2P DIRETA estabelecida!

    Note over Host,Player: 4. Túnel de Jogo Ativo (WebRTC DataChannel)
    Player->>Host: Pacotes do Minecraft (Chunks, Movimentação, Blocos)
    Host->>Player: Resposta do Servidor do Jogo
```

### O papel do STUN:
O servidor STUN **não transmite dados do seu jogo**. Ele é apenas um espelho: ele responde um pacote minúsculo dizendo qual é o IP e a porta visíveis da sua conexão de internet. Depois dessa resposta, o STUN não participa mais de nada.

---

## 3. Multiplexação Dinâmica de Canais

Em jogos como o Minecraft Java Edition, a rede não usa uma única conexão TCP estática:
1. **Server List Ping:** O cliente abre uma conexão TCP rápida para pedir a lista de jogadores e o ícone do servidor, e fecha logo em seguida.
2. **Player Login:** Quando o jogador clica em entrar, uma nova conexão TCP é aberta para o processo de handshake, autenticação e fluxo contínuo do mundo.
3. **Múltiplos Jogadores:** Se mais amigos entrarem, cada um abre suas próprias conexões.

### Como o PlayP2P lida com isso:

Em vez de empacotar todos os fluxos em uma fila única (o que causaria lentidão se um pacote atrasasse), o PlayP2P cria **um WebRTC DataChannel dedicado para cada conexão TCP**:

```mermaid
graph LR
    subgraph Player Machine
        MC[Minecraft Client] <-->|TCP :6768| CB[PlayP2P Client Loopback]
    end

    subgraph Direct P2P WebRTC Tunnel
        CB <-->|DataChannel 'stream-1' (Ping)| HB[PlayP2P Host]
        CB <-->|DataChannel 'stream-2' (Game)| HB
        CB <-->|DataChannel 'control' (RTT)| HB
    end

    subgraph Host Machine
        HB <-->|TCP :25565| GS[Minecraft Server]
    end
```

* **Canal `control`:** Envia pings periódicos para medir a latência real de ida e volta (RTT).
* **Canais `stream-N`:** Cada novo socket aceito pelo loopback do cliente instancia instantaneamente um canal de dados isolado no motor WebRTC.
* **Isolamento de Erros:** Se o Minecraft fechar uma conexão de ping, apenas o canal correspondente é finalizado, sem interromper o túnel principal ou outros jogadores.

---

## 4. Compressão Inteligente de Tokens (Sinalização Offline)

Para que dois computadores iniciem um canal WebRTC, eles precisam trocar uma descrição de sessão (**SDP** - Session Description Protocol).
Normalmente, um SDP com candidatos ICE possui **mais de 2.500 caracteres**, cheio de cabeçalhos redundantes.

O PlayP2P aplica uma pipeline de compressão:

$$\text{SDP Original (2500+ bytes)} \xrightarrow{\text{JSON compacto}} \xrightarrow{\text{zlib (Best Compression)}} \xrightarrow{\text{Base64 RawURL}} \text{Token (250-350 bytes)}$$

O resultado é um código limpo como `P2P-OFFER-eNrMl...` que pode ser colado em qualquer aplicativo de chat sem quebras de linha ou caracteres corrompidos.
