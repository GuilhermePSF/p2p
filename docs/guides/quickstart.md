# 🚀 Guia de Início Rápido

Aprenda a conectar com seu amigo no Minecraft usando o **PlayP2P** em menos de 2 minutos.

---

## Cenário: Jogando com um Amigo pela Internet

### Passo 1: O Host abre o Mundo para LAN
1. Abra o Minecraft no seu computador e carregue o seu mundo singleplayer.
2. Pressione **Esc** no teclado e clique em **Open to LAN** (*Abrir para LAN*).
3. O jogo exibirá no chat a porta local escolhida (exemplo: `54321` ou `25565`).

---

### Passo 2: O Host cria a Sala no PlayP2P
1. Abra o PlayP2P no seu computador:
    * No Windows: dê um duplo clique no arquivo `playp2p.exe`.
    * No Linux: execute `./playp2p`.
2. Na aba **Host Game (Server)**:
    * Digite a porta do seu Minecraft (exemplo: `54321`).
    * Clique no botão **"Generate Host Invite Code"**.
3. O PlayP2P vai coletar seus candidatos de rede via STUN e gerar um código como:
   ```
   P2P-OFFER-eNrMl01v...
   ```
4. Clique em **"Copy Invite Code"** e envie esse texto para seu amigo no Discord, WhatsApp ou chat.

---

### Passo 3: O Amigo conecta na Sala
1. O seu amigo abre o `playp2p` no computador dele.
2. Na aba **Join Game (Player)**:
    * Deixe a porta loopback padrão: `25565`.
    * Cole o código que você enviou (`P2P-OFFER-...`).
    * Clique em **"Generate Join Answer Code"**.
3. Um novo código de resposta será gerado (`P2P-ANSWER-...`).
4. Seu amigo clica em **"Copy Answer Code"** e envia de volta para você.

---

### Passo 4: O Host confirma a Conexão
1. No seu PlayP2P (Host), cole o código `P2P-ANSWER-...` no campo **"Paste Player's Answer Code here"**.
2. Clique no botão **"Connect P2P Tunnel"**.
3. Em menos de 1 segundo, ambas as janelas mudarão para o status verde:
   ```
   ⚡ P2P Connection State: CONNECTED (15 ms)
   ```

---

### Passo 5: Seu Amigo entra no Minecraft!
1. No Minecraft do seu amigo:
    * Vá em **Multiplayer** (*Multijogador*).
    * Clique em **Direct Connection** (*Conexão Direta*).
    * Digite:
      ```
      localhost:25565
      ```
2. Clique em **Join Server**!
3. O boneco do seu amigo vai spawnar dentro do seu mundo, com conexão direta de alta velocidade!
