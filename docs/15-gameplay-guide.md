# NETRISE: guida completa al modello di gioco

Questa guida spiega NETRISE partendo da zero e descrive il comportamento
attualmente implementato nella codebase. I numeri provengono dal catalogo
`assets/content/catalog.json`; sono valori di bilanciamento e possono cambiare
senza cambiare il modello del gioco.

NETRISE è un incremental strategy game offline per terminale. Il giocatore
sceglie una campagna:

- **Runner**: costruisce una rete clandestina, produce bot e attacca asset
  corporativi per estrarre crediti e dati.
- **Corporation**: costruisce asset commerciali, genera capitale, investe nel
  mercato e difende la propria infrastruttura dalle incursioni.

Le due campagne usano lo stesso motore di simulazione, ma hanno risorse,
decisioni e obiettivi diversi. Non si combatte contro altri giocatori e non si
eseguono intrusioni reali: tutti gli attacchi sono simulazioni fictionali.

### Orientarsi nella UI a pannelli

Da 80×24 in su, lo **Status** mostra sempre risorse e produzione, anche mentre
compri o prepari operazioni. Il compute cresce automaticamente; i crediti
automatici richiedono **Autodialer** e la policy contratti attiva nel pannello
`5`. `+10/4s` significa un pagamento di 10 crediti ogni 4 secondi logici,
non un pagamento ogni secondo. L'automazione si ferma al budget configurato.

Premi `2` per selezionare il pannello economia, poi **←/→**, `[`/`]` oppure
`H` per cambiare scheda nello stesso pannello:

- **Upgrades**: solo upgrade che non possiedi ancora.
- **Hardware**: quantità posseduta e costo della prossima unità; acquisti ripetibili.
- **Installed**: inventario in sola lettura di upgrade, hardware e tecnologie
  completate, con i loro effetti. Gli upgrade comprati e le ricerche concluse
  spariscono dagli elenchi degli acquistabili, ma rimangono qui anche riaprendo
  il salvataggio.

`Tab` cambia invece **pannello**. `↑/↓` selezionano una voce e `Invio` esegue
l'azione indicata nella barra in basso; nell'inventario non acquista nulla.
Gli errori sono rossi e hanno il prefisso `ERROR:` anche senza colori.

## 1. Come si svolge una partita

La partita è una sequenza di comandi del giocatore e tick simulati.

```mermaid
flowchart LR
    A[Apri la campagna] --> B[Leggi risorse e obiettivo]
    B --> C[Produci risorse passive o manuali]
    C --> D[Compra generatori, upgrade o asset]
    D --> E[Prepara un'operazione]
    E --> F[Il motore risolve i tick]
    F --> G[Leggi eventi e risultato]
    G --> C
    G --> H{Prestige disponibile?}
    H -- No --> C
    H -- Sì --> I[Reset della run e bonus permanenti]
    I --> C
```

Un **tick** equivale a un secondo logico. A ogni tick il motore aggiorna
produzione, consumi, lavori sicuri, automazioni, combattimenti e recupero dei
metri di rischio. La grafica può essere più veloce o più lenta, ma non cambia
il risultato della simulazione.

Il giocatore non modifica direttamente lo stato: ogni azione è un comando,
per esempio `BuyUpgrade`, `QueueFabrication` o `StartBattle`. Il motore
controlla prima tutti i requisiti; se un comando è impossibile, non viene
spesa nessuna risorsa.

## 2. Le categorie di risorse

Ogni campagna distingue quattro tipi di valori.

| Categoria | Significato | Esempi |
|---|---|---|
| Stock | quantità che possiedi e spendi | crediti, capitale, data, bot |
| Capacità | limite o potenza disponibile | compute/s, bot capacity, ICE capacity |
| Flusso | variazione nel tempo | +2 compute/s, +4 capitale/tick |
| Metro | pressione o qualità, non denaro | heat, reputation, exposure |

### Crediti e capitale

Per il Runner la valuta è il **credito**. Serve per comprare upgrade,
generatori, recon e fabbricazione dei bot.

Per la Corporation la valuta è il **capitale**. Serve per costruire asset,
comprare ICE, riparare danni, fare R&D, isolare asset ed espandere il mercato.

Sono numericamente simili nel motore, ma non sono intercambiabili tra le due
fazioni.

### Compute

Il **compute** è capacità di calcolo accumulata. Per il Runner cresce
automaticamente e viene consumato per fabbricare bot. È quindi sia produzione
passiva sia carburante per preparare le operazioni.

La Corporation possiede compute per i propri sistemi e lo usa soprattutto per
R&D automatico; ogni tick riceve compute dalla propria infrastruttura di base.

### Bot e ICE

- I **bot** sono le unità offensive del Runner. Si producono consumando
  compute e crediti, poi si impegnano negli attacchi.
- L'**ICE** è la riserva difensiva della Corporation. Si compra a capitale e
  può essere usato durante un'incursione.

Le unità impegnate in una battaglia sono temporaneamente fuori dalla riserva.
Alla fine possono sopravvivere, essere distrutte o tornare dopo un ritiro.

### Data e research

La **data** è la conoscenza estratta dai target. Non è una valuta iniziale:
arriva soprattutto dalle vittorie del Runner e viene spesa nella ricerca.

La **research** della Corporation è invece un contatore ottenuto tramite R&D.
Quando raggiunge determinate soglie, completa tecnologie automaticamente.

### Intel e access

- **Intel** è informazione sul singolo target. Aumenta con la recon e riduce
  l'incertezza sulla difesa.
- **Access** è un permesso temporaneo ottenuto dopo un breach. Permette di
  raggiungere asset successivi per un numero limitato di tick.

### Heat, reputation ed exposure

- **Heat** misura quanto il Runner è diventato visibile. Gli attacchi e le
  dottrine rumorose lo aumentano.
- **Reputation** misura la qualità operativa della Corporation. Se scende,
  il capitale prodotto diminuisce.
- **Exposure** misura quanto la Corporation è esposta a intrusioni e problemi.
  Un'esposizione alta riduce i ricavi.

## 3. Campagna Runner: il modello completo

### Stato iniziale

Il Runner parte con:

| Risorsa | Valore iniziale |
|---|---:|
| Crediti | 25 |
| Compute | 2 |
| Compute prodotto | 2/s |
| Bot | 0 |
| Capacità bot | 20 |
| Capacità data | 100 |

### Primo ciclo: dai contratti ai bot

Il contratto manuale è gratuito e produce `+10 crediti`. Il primo obiettivo è
raccogliere crediti e comprare il **Secondhand Compiler** a 75 crediti.

```mermaid
flowchart TD
    A[25 crediti iniziali] --> B[Contratti manuali]
    B --> C[75 crediti]
    C --> D[Secondhand Compiler - 75]
    D --> E[Fabbricazione disponibile]
    E --> F[Spendi 10 compute + 2 crediti]
    F --> G[1 bot dopo 3 tick]
    G --> H[Bot nella riserva, massimo 20]
```

Il Compiler è il primo vero gate: senza di esso non puoi né fabbricare bot né
iniziare un battle.

### Aumentare la produzione

Il Runner può aumentare il compute con:

| Oggetto | Costo | Effetto |
|---|---:|---|
| Salvaged Rig | 50 crediti | +1 compute/s |
| Rental Compute | 250 crediti | +6 compute/s |
| Salvaged Clock | 60 crediti | +1 compute/s |
| Cold-Soldered Array | 10 data | +1 compute/s |

Il compute non viene speso per comprare gli upgrade: viene consumato quando
fabbrichi bot o, in futuro, per altri lavori sicuri.

### Recon e intel

Con **Street Contacts** a 150 crediti si sblocca la recon. Una recon del primo
target costa 10 crediti, dura 15 tick e concede 45 intel.

La recon non è necessaria per lanciare il primo attacco, ma il suo scopo è
rendere leggibile il rischio: il Runner vede una stima della quantità di ICE e
della difficoltà invece di dover impegnare bot alla cieca.

### Il primo breach

Per iniziare un breach servono:

1. Secondhand Compiler acquistato;
2. almeno un bot nella riserva;
3. un target raggiungibile;
4. un numero di bot impegnabile;
5. una dottrina valida.

Il Runner sceglie sempre tre cose:

```mermaid
flowchart LR
    A[Target] --> D[Preflight]
    B[Commitment: quanti bot] --> D
    C[Doctrine] --> D
    D --> E[Battle automatica]
    E --> F{Esito}
    F -->|Victory| G[Crediti + data + access]
    F -->|Defeat| H[Bot persi + heat]
    F -->|Withdraw| I[Bot sopravvissuti tornano]
    F -->|Timeout| J[Difensore vince, superstiti tornano]
```

Le tre dottrine sono:

| Dottrina | Attacco | Perdite | Heat | Uso tipico |
|---|---:|---:|---:|---|
| Balanced | 100% | 100% | 100% | scelta equilibrata |
| Stealth | 82% | 75% | 55% | ridurre rischio e visibilità |
| Overload | 125% | 130% | 170% | chiudere rapidamente pagando un prezzo |

Durante il battle il motore applica danni, perdite, trace e passaggio tra i
layer ogni secondo. È possibile rinforzare una volta oppure ritirarsi.

### Catena dei target

```mermaid
flowchart TD
    T1[t_01 Holloway Relay 01\n40 crediti + 10 data] --> T2[t_02 Dispatch Vault\n90 crediti + 25 data]
    T2 --> T3[t_03 Kuroda Archive\n150 crediti + 60 data]
    T3 --> T4[t_04 Meridian Identity Hub\n240 crediti + 90 data]
    T4 --> T5[t_05 Obsidian Black Vault\n400 crediti + 150 data]
```

Una vittoria sul target precedente rende raggiungibile il successivo. Ogni
target ha layer, ICE, ricompensa, limite di durata e cooldown. Dopo un raid il
target non può essere ripetuto immediatamente.

### Upgrade Runner e loro funzione

| Upgrade | Costo | Cosa abilita o migliora |
|---|---:|---|
| Secondhand Compiler | 75 | bot, battle |
| Salvaged Clock | 60 | compute |
| Heat Sink Array | 125 | riduce heat |
| Proxy Ledger | 100 | aumenta lo Stealth |
| Stolen Memory Bank | 100 | +25 capacità bot |
| Street Contacts | 150 | recon |
| Packet Scheduler | 125 | fabbricazione automatica e più veloce |
| Autodialer | 150 | contratti automatici |
| Signal Profiler | 175 | recon automatica e più veloce |
| Black Archive | 250 | -25% costo ricerca |

Gli upgrade sono acquisti unici. Il motore non impone una sequenza rigida per
comprarli, ma alcune azioni successive richiedono l'upgrade corretto.

### Ricerca Runner

La ricerca usa la data ottenuta dai breach.

```mermaid
flowchart TD
    A[10 data] --> B[Cold-Soldered Array\n+1 compute/s]
    B --> C[Layer Mapping\n20 data, +8% attacco]
    B --> D[Quiet Relay\n20 data, Stealth meno rumoroso]
    C --> E[Routine Scripting\n30 data, automazioni più frequenti]
```

`Layer Mapping` e `Quiet Relay` richiedono il primo nodo. `Routine Scripting`
richiede `Layer Mapping`.

### Automazione Runner

L'automazione non è gratuita né infinita: si compra, si configura e si limita
con un budget.

```mermaid
flowchart LR
    A[Autodialer] --> B[Contratti automatici]
    C[Packet Scheduler] --> D[Fabbricazione automatica]
    E[Signal Profiler] --> F[Recon automatica]
    B --> G[Budget raggiunto]
    D --> G
    F --> G
    G --> H[La singola policy si spegne]
```

L'automazione produce o spende solo durante i tick consentiti e non effettua
raid automatici mentre il gioco è chiuso.

### Identity Burn

Quando la run ha estratto almeno 10.000 data, il Runner può fare prestige.

Perde la progressione locale della run, ma mantiene Ghost Keys e riceve bonus
per le run future. La ricompensa è proporzionale alla radice quadrata della
data estratta nella run.

## 4. Campagna Corporation: il modello completo

### Stato iniziale

La Corporation parte con:

| Risorsa | Valore iniziale |
|---|---:|
| Capitale | 100 |
| Compute | 2 |
| ICE | 3 |
| Capacità ICE | 5 |
| Reputation | 80% |
| Starter Client | +2 capitale/tick |

### Primo ciclo: costruire un'azienda

```mermaid
flowchart TD
    A[100 capitale] --> B[Transit Hosting - 75]
    B --> C[Produzione del Transit: +4/tick]
    C --> D[Security Desk - 90]
    D --> E[Capacità ICE +3]
    E --> F[Compra ICE: 10 capitale/unità]
    F --> G[Archive Server - 150]
    G --> H[+7 capitale/tick, upkeep 2/tick]
```

La Corporation non costruisce un esercito offensivo. Costruisce asset che
producono capitale, poi investe parte di quel capitale nella sicurezza e nella
crescita.

### Asset Corporation

| Asset | Costo | Produzione | Upkeep | Funzione |
|---|---:|---:|---:|---|
| Starter Client | iniziale | +2/tick | 0 | base economica |
| Transit Hosting | 75 | +4/tick | 0 | primo asset produttivo |
| Security Desk | 90 | +1/tick | 1/tick | +3 capacità ICE |
| Archive Server | 150 | +7/tick | 2/tick | asset redditizio e sensibile |

I ricavi sono modificati da domanda, reputation ed exposure. Se la Corporation
ha reputation bassa o exposure alta, il rate effettivo si riduce.

### Incursioni e difesa

Durante il gioco attivo il motore può generare un'incursione ogni 30 tick. Il
Runner NPC impegna 8 bot contro un asset operativo.

```mermaid
sequenceDiagram
    participant C as Corporation
    participant E as Motore
    participant R as Incursione NPC
    E->>C: Audit sospetto dopo 30 tick
    E->>R: Impegna 8 bot
    R->>C: Attacca l'asset operativo di maggior valore
    C->>E: Deploy Reserve ICE oppure Isolate Asset
    E->>C: Battle result, danno, exposure e capitale aggiornati
    C->>C: Ripara l'asset o attende la riattivazione
```

La Corporation può usare una sola risposta d'emergenza per incursione:

- **Deploy Reserve ICE**: porta ICE dalla riserva alla difesa;
- **Isolate Asset**: spende 10–25 capitale, sospende l'asset per 15–30 tick e
  chiude l'incursione.

Se l'integrità di un asset arriva a zero, l'asset si disattiva. La riparazione
costa 1 capitale per punto di integrità.

### R&D Corporation

Un'operazione R&D costa 200 capitale, consuma 1 compute e produce 10 research.
La research sblocca tecnologie a soglia:

```mermaid
flowchart LR
    A[R&D: 200 capitale] --> B[+10 research]
    B --> C{20 research}
    C --> D[Network Efficiency\n+1 capitale/tick]
    B --> E{40 research}
    E --> F[Lean Operations\n-25% upkeep]
```

La Corporation può automatizzare R&D, ma solo con un budget e una soglia di
compute protetta. L'automazione non spende durante il tempo offline.

### Mercato

L'espansione di mercato aumenta la domanda e la valuation:

| Espansione | Costo | Influenza richiesta | Bonus domanda | Valuation |
|---|---:|---:|---:|---:|
| Metro Contracts | 150 capitale | 0 | +10% | +150 |
| Regional Exchange | 300 capitale | 10 | +10% | +300 |
| Civic Grid | 600 capitale | 20 | +10% | +600 |

La domanda parte da 100%. Ogni espansione rende la Corporation più redditizia,
ma aumenta anche il valore che vale la pena difendere.

### Restructuring

Quando la valuation della run raggiunge almeno 1.000, la Corporation può fare
prestige.

Perde capitale, asset, ICE, exposure e mercato, ma mantiene Patent Shares e
ottiene bonus permanenti per le run successive.

## 5. Cosa succede mentre il gioco è aperto

Il tick engine segue concettualmente questo ordine:

```mermaid
flowchart TD
    A[Tick +1] --> B[Produzione base]
    B --> C[Consumi e upkeep]
    C --> D[Fabbricazione e recon]
    D --> E[Automazioni con budget]
    E --> F[Battle o incursione]
    F --> G[Heat, exposure e recuperi]
    G --> H[Eventi e aggiornamento interfaccia]
```

Le battle sono sempre legate ai tick logici. Mettere in pausa la schermata
ferma l'avanzamento; cambiare la velocità 1x/2x/4x cambia il tempo di
visualizzazione, non le regole.

## 6. Cosa succede quando chiudi il gioco

Il tempo offline è sicuro e limitato. Al caricamento vengono riconciliati solo
produzione passiva e lavori consentiti.

```mermaid
flowchart TD
    A[Chiudi il gioco] --> B[Passa del tempo reale]
    B --> C{Riapri}
    C --> D[Calcola tempo trascorso]
    D --> E[Limita il tempo effettivo a 8 ore]
    E --> F[Accredita produzione sicura]
    F --> G[Mostra digest offline]
    G --> H[Riprendi la campagna]
```

Offline non accadono:

- raid del Runner;
- incursioni contro la Corporation;
- perdita di bot;
- distruzione di asset;
- crescita illimitata dell'AI;
- aumento punitivo del rischio.

## 7. La progressione vista come due macchine diverse

```mermaid
flowchart TB
    subgraph Runner
        R1[Contratti] --> R2[Crediti]
        R3[Compute] --> R4[Bot]
        R2 --> R4
        R4 --> R5[Breach]
        R5 --> R6[Data + access]
        R6 --> R7[Research e upgrade]
        R7 --> R8[Automazione]
        R8 --> R4
    end

    subgraph Corporation
        C1[Starter Client] --> C2[Capitale]
        C2 --> C3[Asset]
        C2 --> C4[ICE e sicurezza]
        C3 --> C2
        C4 --> C5[Incursioni contenute]
        C2 --> C6[R&D]
        C6 --> C7[Tecnologie]
        C2 --> C8[Mercato]
        C8 --> C2
    end
```

Il Runner cresce trasformando **tempo e crediti in bot**, poi trasformando bot
in **data e accesso**.

La Corporation cresce trasformando **capitale in asset**, poi trasformando
asset protetti in **ricavi, ricerca e valuation**.

## 8. Sintesi pratica: cosa devo fare adesso?

### Se stai giocando Runner

1. Raccogli contratti.
2. Compra `Secondhand Compiler`.
3. Accumula compute e crea bot.
4. Compra `Salvaged Rig` per accelerare il compute.
5. Compra `Street Contacts` se vuoi informazioni sul target.
6. Attacca `t_01` con una commitment prudente.
7. Incassa crediti e data.
8. Compra ricerca e upgrade.
9. Sblocca automazioni con budget.
10. Continua verso `t_02`–`t_05`.

### Se stai giocando Corporation

1. Costruisci `Transit Hosting`.
2. Costruisci `Security Desk`.
3. Riempi la riserva ICE.
4. Costruisci `Archive Server`.
5. Osserva e gestisci la prima incursione.
6. Ripara o isola gli asset quando serve.
7. Accumula 200 capitale e fai R&D.
8. Sblocca `Network Efficiency` e `Lean Operations`.
9. Espandi il mercato in tre tier.
10. Raggiungi 1.000 valuation per il Restructuring.

## 9. Nota sulla codebase attuale

Questa guida descrive l'implementazione attuale, non solo le proposte di
design. Alcune regole dei documenti precedenti sono ancora ipotesi di
bilanciamento. In particolare:

- il `Security Desk` dà `+3 ICE capacity` nel catalogo corrente;
- il Runner può iniziare la recon solo dopo `Street Contacts`;
- il Runner può attaccare `t_01` senza aver completato la recon;
- ogni automazione ha un budget e si ferma raggiunto il limite;
- il tempo offline non risolve battaglie o incursioni;
- il motore è deterministico dato lo stesso seed, stato, comandi e numero di
  tick.

