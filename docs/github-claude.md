# Claude su GitHub: @claude

La review automatica di ogni PR con Claude (`claude-code-review.yml`) è stata tolta: le PR le rivede
Codex, già attivo sul repository. Resta un workflow:

| File | Quando parte | Cosa fa |
|---|---|---|
| `.github/workflows/claude.yml` | quando qualcuno con permesso di scrittura scrive `@claude` in una issue, in un commento o in una review | risponde, spiega, rifà la review o, se glielo chiedi, fa le modifiche e le pusha sul branch della PR |

Usa `anthropics/claude-code-action@v1` e il tuo abbonamento Claude (Pro, Max, Team…),
non una chiave API a consumo.

## Da fare una volta sola

1. **Installa la Claude GitHub App** sul repository `nido`:
   https://github.com/apps/claude, poi *Configure*, poi seleziona il repository. Se l'hai già
   installata per questa sessione cloud, controlla solo che il repository sia incluso.
2. **Crea il token** sul tuo computer, nel terminale:
   ```sh
   claude setup-token
   ```
   Stampa un token legato al tuo abbonamento. Non incollarlo in chat né in un file del repo.
3. **Aggiungi il segreto** su GitHub: *Settings → Secrets and variables → Actions → New repository
   secret*, con nome `CLAUDE_CODE_OAUTH_TOKEN` e come valore il token.
4. **Porta il workflow su `main`.** Parte solo dal branch predefinito (GitHub esegue i workflow dei
   commenti da `main`).

In alternativa ai passi 1–3: in un terminale nella cartella del repo esegui `claude` e poi
`/install-github-app`. Fa tutto da sé e apre una PR con i suoi workflow; in quel caso tieni i suoi
o questi, non entrambi.

## Come si usa

- In un commento della PR: `@claude perché questo è un problema?`, `@claude correggi il punto 2`,
  `@claude rifai la review`.

## Da sapere

- **Consumo:** ogni `@claude` usa la quota del tuo abbonamento.
- **Token personale:** il token è legato a chi ha eseguito `claude setup-token`. Se un giorno il
  repository sarà condiviso con altri, conviene una chiave API (`ANTHROPIC_API_KEY`).
- **CI, solo a mano:** Actions → `desktop` → Run workflow, scegliendo il branch. Gira su Linux: Go (vet,
  test di Desk, compilazione per macOS e Windows), app desktop (UI e core Tauri) e crate della voce. Dal 22
  dicembre 2026 non parte più da sola su `main` e sulle PR, per tenere i minuti del piano gratuito per
  gli exe (`desktop-release`). Su una PR quindi non compare nessun controllo: **prima di unire, i test si
  lanciano in locale** (comandi in [AGENTS.md](../AGENTS.md), sezione «Verification»).
  La CI di upstream `ci.yml` (macOS, Windows, Flutter, firmware) è anch'essa manuale: i minuti macOS
  contano dieci volte.
- Esiste anche la **Code Review gestita** di Anthropic, senza workflow, ma solo per i piani Team ed
  Enterprise.
