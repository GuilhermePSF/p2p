# ⌨️ Modo Terminal TUI

Para quem prefere utilizar a linha de comando ou estiver conectado via SSH, o PlayP2P inclui uma interface de terminal interativa rica construída com o framework **Charmbracelet Bubbletea** e estilizada com **Lipgloss**.

---

## Como Iniciar

Execute com a flag `--tui`:

```bash
./bin/playp2p --tui
```

---

## Atalhos de Teclado

| Tecla | Ação |
| :--- | :--- |
| `1` | Seleciona o modo **Host Game (Server)** |
| `2` | Seleciona o modo **Join Game (Player)** |
| `Tab` / `Shift+Tab` | Alterna o foco entre campos de texto e botões |
| `Enter` | Executa a ação do botão com foco ou gera os códigos |
| `c` | **Copia o token gerado** diretamente para a área de transferência do sistema |
| `b` | Interrompe o túnel ativo e **volta para o Menu Principal** |
| `q` ou `Ctrl+C` | Fecha e encerra o aplicativo com segurança |

---

## Visualização no Terminal

* **Menu Principal:** Permite alternar rapidamente entre criar sala ou entrar em sala.
* **Dashboard ao Vivo:** Exibe distintivos coloridos de status (`CONNECTED`, `CONNECTING`), latência medida (`⚡ 14 ms`), volume de dados transferidos e uma janela rolável com os logs das conexões.
