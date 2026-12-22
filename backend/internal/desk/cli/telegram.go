package cli

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"
	"unicode"

	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/telegram"
)

// TelegramUsage describes Telegram's command. It is apart from Usage and Run:
// the older agentctl has a telegram command of its own.
const TelegramUsage = `  agentctl telegram setup|status|off   notices and answers on Telegram
`

const telegramIntro = `Nidō può avvisarti su Telegram e portare le tue risposte alle sessioni.

Prima di continuare:
- cartella, titolo della sessione, comandi e domande passano dai server di
  Telegram. Le chat con un bot non sono cifrate da un capo all'altro.
- chi ha in mano il tuo Telegram potrà approvare permessi e scrivere alle
  sessioni su questo computer.

1. In Telegram apri @BotFather, manda /newbot e segui le istruzioni.
2. Incolla qui il token che ti dà (resta su questo computer).

Token: `

// Telegram is `agentctl telegram …`.
func Telegram(args []string) int {
	what := ""
	if len(args) == 1 {
		what = args[0]
	}
	var err error
	switch what {
	case "setup":
		err = telegramSetup()
	case "status":
		s, e := telegram.Load(telegram.File())
		switch {
		case errors.Is(e, os.ErrNotExist):
			fmt.Println("Telegram non è collegato.")
		case e != nil:
			err = e
		case s.Paused:
			fmt.Printf("Telegram è collegato con @%s, avvisi in pausa.\n", s.Bot)
		default:
			fmt.Printf("Telegram è collegato con @%s.\n", s.Bot)
		}
	case "off":
		if err = os.Remove(telegram.File()); err == nil || errors.Is(err, os.ErrNotExist) {
			err = nil
			fmt.Println("Telegram è scollegato. Il bot esiste ancora: per eliminarlo, manda /deletebot a @BotFather.")
		}
	default:
		fmt.Fprint(os.Stderr, TelegramUsage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentctl telegram:", err)
		return 1
	}
	return 0
}

func telegramSetup() error {
	if _, err := os.Stat(telegram.File()); err == nil {
		return errors.New("è già collegato. Per rifarlo, prima: agentctl telegram off")
	}
	if err := home.Ensure(); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Print(telegramIntro)
	in := bufio.NewReader(os.Stdin)
	line, _ := in.ReadString('\n')
	token := strings.TrimSpace(line)
	if !telegram.ValidToken(token) {
		return errors.New("non sembra il token di un bot")
	}
	return pair(ctx, telegram.NewBot(token), token, in, os.Stdout, 5*time.Minute)
}

// pair waits for the person to send the bot a code only this terminal shows,
// then asks here whether it is them.
func pair(ctx context.Context, bot *telegram.Bot, token string, in *bufio.Reader, out io.Writer, limit time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	me, err := bot.Me(ctx)
	if err != nil {
		return err
	}
	secret := make([]byte, 12)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	code := hex.EncodeToString(secret)
	fmt.Fprintf(out, "\n3. Entro %d minuti apri questo indirizzo e premi Avvia:\n\n   https://t.me/%s?start=%s\n\n   Oppure manda al bot: /start %s\n\n", int(limit.Minutes()), me.Username, code, code)
	var next int64
	for {
		list, err := bot.Updates(ctx, next, 25*time.Second)
		if ctx.Err() != nil {
			return errors.New("nessuno ha mandato il codice: non è stato collegato niente")
		}
		if err != nil {
			fmt.Fprintln(out, "  riprovo:", err)
			select {
			case <-ctx.Done():
			case <-time.After(3 * time.Second):
			}
			continue
		}
		for _, u := range list {
			next = u.ID + 1
			m := u.Message
			if m == nil || m.From == nil || m.Chat.Type != "private" || strings.TrimSpace(m.Text) != "/start "+code {
				continue
			}
			who := printable(m.From.FirstName)
			if m.From.Username != "" {
				who += " (@" + printable(m.From.Username) + ")"
			}
			fmt.Fprintf(out, "Ha scritto %s. Sei tu? Potrà approvare permessi su questo computer. [s/N] ", who)
			line, _ := in.ReadString('\n')
			if !isYes(line) {
				return errors.New("non è stato collegato niente")
			}
			done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
			defer cancel()
			_, _ = bot.Updates(done, next, 0) // the code is used: the service won't see it
			if err := telegram.Save(telegram.File(), telegram.Settings{Token: token, Bot: me.Username, Chat: m.Chat.ID, User: m.From.ID}); err != nil {
				return err
			}
			_ = bot.Commands(done)
			_, _ = bot.Send(done, m.Chat.ID, "Collegato a Nidō. Manda /aiuto per vedere che cosa posso fare.", nil)
			fmt.Fprintln(out, "Collegato. Funziona mentre Nidō è acceso. Per scollegare: agentctl telegram off")
			return nil
		}
	}
}

// printable drops what could move the terminal's cursor or colour its text.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
}
