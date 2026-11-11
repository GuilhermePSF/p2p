# 🖥️ Modo Desktop GUI (Padrão)

O modo gráfico do PlayP2P é o modo padrão de execução ao iniciar o binário sem parâmetros adicionais.

---

## Como Funciona

Ao executar:
```bash
# No Linux
./bin/playp2p

# No Windows
playp2p.exe
```

1. O PlayP2P inicia um micro-servidor local de alta performance na porta `38241` (ou em uma porta livre).
2. O lançador nativo ([`internal/gui/launcher.go`](file:///home/gui/dev/go/playp2p/internal/gui/launcher.go)) detecta o navegador padrão do sistema (como Brave, Chrome, Edge ou Chromium) e o abre em **Modo Aplicativo Dedicado (`--app`)**.
3. A janela surge sem barras de endereço, abas ou elementos de navegador, comportando-se exatamente como um aplicativo desktop nativo.

---

## Funcionalidades da Interface Gráfica

* **Abas Rápidas:** Alterne entre **Host Game** e **Join Game** com um único clique.
* **Cópia Instantânea:** Botões de copiar para a área de transferência que eliminam a necessidade de selecionar textos longos manualmente.
* **Métricas em Tempo Real:**
    * **Ping (RTT):** Medição ativa de latência enviada através de canais de controle WebRTC.
    * **Conexões Ativas:** Contagem de jogadores conectados simultaneamente ao servidor.
    * **Upload / Download:** Contadores de bytes totais e taxas de transferência (KB/s, MB/s) atualizados a cada segundo via WebSockets.
* **Console de Logs Integrado:** Visualização de todos os eventos da conexão P2P com marcação colorida (`[INFO]`, `[P2P]`, `[CONN]`, `[ERROR]`).

---

## Opções do Modo GUI

Se você precisar rodar duas instâncias na mesma máquina (para testes) ou se a porta padrão estiver ocupada:

```bash
./bin/playp2p --gui-port 38242
```
