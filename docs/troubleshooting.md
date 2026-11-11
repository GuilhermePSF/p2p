# 🔧 Resolução de Problemas Comuns

Guia de soluções para as situações mais frequentes encontradas durante o uso do PlayP2P.

---

## 1. "Address already in use" (Endereço já em uso)

### Causa:
Ocorre quase exclusivamente durante **testes locais na mesma máquina**.
Se o Minecraft ou o PlayP2P Host já estiver escutando na porta `25565` (ou `6767`), a segunda instância do PlayP2P não pode registrar o loopback do cliente na mesma porta no mesmo computador.

### Solução:
Na tela do **Join Game**, mude a **Local Loopback Port** para qualquer outra porta livre (por exemplo: `25566` ou `6768`).
No Minecraft, entre em `localhost:25566`.

> *(Nota: Esse problema não acontece quando seu amigo joga de outra casa, pois o computador dele estará com a porta livre).*

---

## 2. "That name is already taken" (Esse nome já está em uso)

### Causa:
Ao tentar testar o cliente na mesma máquina usando a **mesma conta de Minecraft que já é o host do mundo**. O servidor do Minecraft rejeita a conexão porque um jogador com o mesmo apelido/UUID já está dentro do servidor.

### Solução:
No inicializador do jogo (como Prism Launcher ou MultiMC), crie um perfil offline com qualquer outro nome (exemplo: `Player2`) e entre com ele.

---

## 3. "P2P Connection State: failed" (Falha na conexão P2P)

### Causa:
Em cerca de 5% a 10% dos casos de conexões residenciais extremas, ambos os jogadores estão atrás de um **Symmetric NAT** restritivo (comum em redes de internet móvel 4G/5G ou redes corporativas/universitárias com firewalls agressivos que bloqueiam UDP).

### Soluções:
1. **Evite redes móveis:** Se você estiver roteando a internet do celular (4G/5G), tente usar sua conexão de fibra ou banda larga fixa via Wi-Fi/cabo.
2. **Ative UPnP no Roteador:** Verifique se o roteador de casa tem a opção UPnP ativada nas configurações avançadas.
3. **Liberar no Firewall do Windows/Linux:** Se o sistema operacional exibir a janela *"Permitir que o aplicativo se comunique em redes públicas e privadas"*, certifique-se de marcar **Permitir**.

---

## 4. O Minecraft não encontra o servidor na lista

### Solução:
1. Certifique-se de que digitou os dois pontos (`:`) entre o endereço e a porta:
   ```text
   localhost:25565
   ```
   e não `localhost.25565` ou apenas `localhost`.
2. Verifique na janela do PlayP2P se o status está verde (**`CONNECTED`**). O Minecraft só conseguirá receber pacotes se o túnel estiver estabelecido.
