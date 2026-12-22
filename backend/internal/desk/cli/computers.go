package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/computers"
	"github.com/iamstedes/nido/backend/internal/desk/home"
)

// ComputersUsage describes the command that joins computers. Like Telegram's
// it is only in Nidō's own agentctl, whose service serves them.
const ComputersUsage = `  agentctl computers                  the computers joined to this one
  agentctl computers share [address]  let others see this one (default :7353)
  agentctl computers invite           a new code, for one more computer
  agentctl computers stop             nobody sees this one any more
  agentctl computers add              see another one: asks for its code
  agentctl computers revoke <name>    shut out one that sees this one
  agentctl computers remove <name>    stop seeing one
`

const shareIntro = `Un altro tuo computer potrà vedere le sessioni di questo in Nidō.

Prima di continuare:
- questo computer ascolterà sulla rete, a %s, finché Nidō è acceso.
- risponde solo ai computer abbinati con un codice, e il collegamento è cifrato.
- un computer abbinato legge titoli, comandi e risposte delle sessioni, approva
  permessi e scrive alle sessioni. Abbina solo computer tuoi.

Accendo la condivisione? [s/N] `

// Computers is `agentctl computers …`.
func Computers(args []string) int {
	return joined(computers.Default(), args, bufio.NewReader(os.Stdin), os.Stdout, os.Stderr)
}

func joined(s computers.Store, args []string, in *bufio.Reader, out, errs io.Writer) int {
	what, rest := "", ""
	if len(args) > 0 {
		what, rest = args[0], strings.TrimSpace(strings.Join(args[1:], " "))
	}
	named := what == "revoke" || what == "remove"
	if named != (rest != "") && what != "share" {
		fmt.Fprint(errs, ComputersUsage)
		return 2
	}
	err := home.Ensure()
	if err == nil {
		switch what {
		case "":
			err = listComputers(s, out)
		case "share":
			err = share(s, rest, in, out)
		case "invite":
			err = showCode(s, out)
		case "stop":
			if err = s.StopSharing(); err == nil {
				fmt.Fprintln(out, "Condivisione spenta. I computer abbinati restano in elenco: per toglierne uno, agentctl computers revoke <nome>")
			}
		case "add":
			err = addComputer(s, in, out)
		case "revoke":
			var p computers.Peer
			if p, err = s.Revoke(rest); err == nil {
				fmt.Fprintf(out, "%s non vede più questo computer.\n", p.Name)
			}
		case "remove":
			var p computers.Peer
			if p, err = s.Unwatch(rest); err == nil {
				fmt.Fprintf(out, "Le sessioni di %s non compaiono più qui. Per chiudere anche l'altro lato, là: agentctl computers revoke <nome>\n", p.Name)
			}
		default:
			fmt.Fprint(errs, ComputersUsage)
			return 2
		}
	}
	if err != nil {
		fmt.Fprintln(errs, "agentctl computers:", err)
		return 1
	}
	return 0
}

func share(s computers.Store, address string, in *bufio.Reader, out io.Writer) error {
	if address == "" {
		address = computers.DefaultAddress
	}
	host, port, err := net.SplitHostPort(address)
	if n, bad := strconv.Atoi(port); err != nil || bad != nil || n < 1 || n > 65535 || host != "" && net.ParseIP(host) == nil {
		return errors.New("l'indirizzo è del tipo :7353 oppure 192.0.2.10:7353")
	}
	fmt.Fprintf(out, shareIntro, address)
	line, _ := in.ReadString('\n')
	if !isYes(line) {
		return errors.New("non è cambiato niente")
	}
	if err := s.StartSharing(address); err != nil {
		return err
	}
	return showCode(s, out)
}

func showCode(s computers.Store, out io.Writer) error {
	code, err := s.Invite()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, `
Sull'altro computer, con Nidō acceso su questo, dai:

   agentctl computers add

e incolla questo codice. Vale una volta sola, per %d minuti. Non darlo ad altri:

%s

Se il sistema chiede se far passare agentctl nel firewall, consenti solo le reti private.
`, int(computers.InviteFor.Minutes()), code)
	return nil
}

func addComputer(s computers.Store, in *bufio.Reader, out io.Writer) error {
	fmt.Fprint(out, "Codice dell'altro computer: ")
	line, _ := in.ReadString('\n')
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	p, err := s.Pair(ctx, line)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Collegato: le sessioni di %s compaiono in Nidō, con il suo nome accanto alla cartella.\n", p.Name)
	return nil
}

func listComputers(s computers.Store, out io.Writer) error {
	if share, on := s.Sharing(); on {
		fmt.Fprintf(out, "Questo computer è condiviso, su %s.\n", share.Address)
	} else {
		fmt.Fprintln(out, "Questo computer non è condiviso.")
	}
	if list := s.Viewers(); len(list) > 0 {
		fmt.Fprintln(out, "\nPossono vederlo:")
		for _, p := range list {
			fmt.Fprintf(out, "  %s  (%s, dal %s)\n", p.Name, p.Fingerprint[:8], p.Since.Local().Format("02/01/2006"))
		}
	}
	list := s.Watched()
	if len(list) > 0 {
		fmt.Fprintln(out, "\nQui si vedono:")
	}
	for _, p := range list {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		state := "risponde"
		if err := s.Check(ctx, p); err != nil {
			state = "non risponde"
		}
		cancel()
		fmt.Fprintf(out, "  %s  (%s, %s)\n", p.Name, p.Fingerprint[:8], state)
	}
	return nil
}
