package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/client"
)

const (
	keepCards = 500             // how many messages can still be answered
	tooLate   = 2 * time.Minute // a text older than this is not delivered
	oneNotice = 2 * time.Minute // how long to insist on one message
	lookEvery = 2 * time.Second // how soon a new pairing, or its end, is seen
)

// card is a message sent to the person that they may answer.
type card struct {
	text    string // as sent
	session string // its key: where a reply goes
	node    string
	picks   []string // the sessions its buttons name (/sessioni)

	perm   string // the open request its buttons decide
	allow  bool   // …and may approve
	reason string // why a needs_you without a request came; "" once cleared

	question, options string // a question as it was shown, for the service to compare
	press, write      bool   // it can be answered with a number, or in words
}

type bridge struct {
	bot  *Bot
	desk *client.Client
	file string

	mu    sync.Mutex
	set   Settings
	cards map[int64]*card
	order []int64 // oldest first
}

// Run serves the pairing in file, whenever there is one, until ctx ends.
// web reaches the service at base.
func Run(ctx context.Context, file string, web *http.Client, base string) {
	run(ctx, file, &client.Client{HTTP: web, Base: base}, NewBot)
}

func run(ctx context.Context, file string, desk *client.Client, dial func(string) *Bot) {
	told := ""
	for ctx.Err() == nil {
		set, err := Load(file)
		if err != nil {
			if why := err.Error(); !errors.Is(err, os.ErrNotExist) && why != told {
				log.Printf("telegram: %s", why)
				told = why
			}
			sleep(ctx, lookEvery)
			continue
		}
		told = ""
		b := &bridge{bot: dial(set.Token), desk: desk, file: file, set: set, cards: map[int64]*card{}}
		b.serve(ctx)
	}
}

// serve works until ctx ends or the pairing changes.
func (b *bridge) serve(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	log.Printf("telegram: on, with @%s", b.set.Bot)
	var both sync.WaitGroup
	both.Add(2)
	go func() { defer both.Done(); b.notices(ctx) }()
	go func() { defer both.Done(); b.answers(ctx) }()
	for sleep(ctx, lookEvery) {
		now, err := Load(b.file)
		if err != nil || now.Token != b.set.Token || now.Chat != b.set.Chat || now.User != b.set.User {
			log.Print("telegram: the pairing changed")
			break
		}
	}
	cancel()
	both.Wait()
}

func (b *bridge) paused() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.set.Paused
}

// send writes text to the person; c (may be nil) is what answers to it mean.
func (b *bridge) send(ctx context.Context, text string, under *markup, c *card) {
	ctx, cancel := context.WithTimeout(ctx, oneNotice)
	defer cancel()
	text = cut(text, maxText)
	id, err := b.bot.Send(ctx, b.set.Chat, text, under)
	if err != nil {
		log.Printf("telegram: message not sent: %v", err)
		return
	}
	if c == nil {
		return
	}
	c.text = text
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cards[id] = c
	b.order = append(b.order, id)
	if len(b.order) > keepCards {
		delete(b.cards, b.order[0])
		b.order = b.order[1:]
	}
}

// ---- from the service to the person --------------------------------------------

func (b *bridge) notices(ctx context.Context) {
	last := ""
	for ctx.Err() == nil {
		first := true
		err := b.desk.Listen(ctx, last, func(event, id string, data []byte) {
			switch event {
			case "tree":
				var t api.Tree
				if first && json.Unmarshal(data, &t) == nil {
					b.catchUp(ctx, t)
				}
				first = false
			case "permission":
				var p api.PermissionRequest
				if json.Unmarshal(data, &p) == nil {
					b.permission(ctx, p)
				}
			case "journal":
				last = id
				var ev api.JournalEvent
				if json.Unmarshal(data, &ev) == nil {
					b.journal(ctx, ev)
				}
			}
		})
		if ctx.Err() == nil {
			log.Printf("telegram: the service's events stopped: %v", err)
			sleep(ctx, lookEvery)
		}
	}
}

// catchUp closes the requests that ended while the stream was down, and tells
// those that opened.
func (b *bridge) catchUp(ctx context.Context, t api.Tree) {
	open := map[string]bool{}
	for _, p := range t.Permissions {
		open[p.ID] = true
		if !b.carded(p.ID) {
			b.permission(ctx, p)
		}
	}
	b.close(ctx, outcome(""), func(c *card) bool { return c.perm != "" && !open[c.perm] })
}

func (b *bridge) carded(perm string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.cards {
		if c.perm == perm {
			return true
		}
	}
	return false
}

func (b *bridge) permission(ctx context.Context, p api.PermissionRequest) {
	if p.State != api.PermOpen {
		b.close(ctx, outcome(p.State), func(c *card) bool { return c.perm == p.ID })
		return
	}
	if b.paused() {
		return
	}
	ctx, cancel := context.WithDeadline(ctx, p.ExpiresAt) // later there is nothing to press
	defer cancel()
	s, n := b.find(ctx, p.SessionKey, p.NodeID)
	text := lang.Pick("🔐 Permesso · ", "🔐 Permission · ") + name(s) + "\n" + who(n.AgentType) + lang.Pick("Vuole usare ", "Wants to use ") + oneLine(p.Tool)
	if p.Detail != "" {
		text += ":\n\n" + p.Detail
	}
	if p.Context != "" {
		text += "\n\n" + p.Context
	}
	c := &card{session: p.SessionKey, node: p.NodeID, perm: p.ID, allow: whole(p.Detail) && units(text) <= maxText-100}
	row := []button{{lang.Pick("✅ Approva", "✅ Approve"), "allow"}, {lang.Pick("⛔ Nega", "⛔ Deny"), "deny"}}
	if !c.allow { // nobody approves what they can't read
		text = cut(text, maxText-100) + lang.Pick("\n\nÈ troppo lungo per vederlo tutto qui: si approva dal computer.", "\n\nToo long to show in full here: approve it on the computer.")
		row = row[1:]
	}
	b.send(ctx, text, &markup{Rows: [][]button{row}}, c)
}

// find looks up a session and a node; what isn't there comes back empty but
// for its folder's stand-in.
func (b *bridge) find(ctx context.Context, session, node string) (api.Session, api.Node) {
	t, err := b.desk.Tree(ctx)
	if err == nil {
		for _, s := range t.Sessions {
			if s.Key != session {
				continue
			}
			for _, n := range s.Nodes {
				if n.ID == node {
					return s.Session, n
				}
			}
			return s.Session, api.Node{}
		}
	}
	return api.Session{Folder: lang.Pick("sessione", "session"), Capabilities: api.Capabilities{SendBlock: api.BlockEnded}}, api.Node{}
}

func (b *bridge) journal(ctx context.Context, ev api.JournalEvent) {
	switch ev.Kind {
	case api.JournalAttentionCleared:
		b.close(ctx, lang.Pick("Non è più in attesa.", "No longer waiting."), func(c *card) bool { return c.node == ev.NodeID && c.reason == ev.Reason })
	case api.JournalNeedsYou:
		if ev.RequestID == "" && !b.paused() { // the others come as "permission"
			b.needsYou(ctx, ev)
		}
	case api.JournalTaskDone:
		if b.paused() {
			return
		}
		s, _ := b.find(ctx, ev.SessionKey, ev.NodeID)
		text := lang.Pick("🏁 Finito · ", "🏁 Done · ") + name(s)
		if ev.Title != "" {
			text += "\n\n" + ev.Title
		}
		b.send(ctx, text, &markup{Rows: [][]button{{{lang.Pick("Leggi la risposta", "Read the answer"), "answer"}}}}, &card{session: ev.SessionKey, node: ev.NodeID})
	}
}

func (b *bridge) needsYou(ctx context.Context, ev api.JournalEvent) {
	s, n := b.find(ctx, ev.SessionKey, ev.NodeID)
	c := &card{session: ev.SessionKey, node: ev.NodeID, reason: ev.Reason}
	switch ev.Reason {
	case "question":
		a := n.Attention
		if a == nil || a.Kind != "question" {
			return // already answered
		}
		text := lang.Pick("❓ Domanda · ", "❓ Question · ") + name(s) + "\n" + who(ev.AgentType) + "\n" + a.Title
		var under *markup
		if options := strings.Split(a.Detail, "\n"); a.Detail != "" {
			text += "\n\n" + numbered(options)
			if s.Capabilities.Choose && len(options) <= 9 && units(text) <= maxText-200 {
				c.question, c.options, c.press, c.write = a.Title, a.Detail, true, s.Capabilities.ChooseText
				under = &markup{Rows: optionRows(len(options))}
			}
		}
		text = strings.TrimSpace(cut(text, maxText-200))
		switch {
		case c.write:
			text += lang.Pick("\n\nScegli un numero, o rispondi a questo messaggio con parole tue.", "\n\nPick a number, or reply to this message in your own words.")
		case !c.press:
			text += lang.Pick("\n\nA questa domanda si risponde sul computer.", "\n\nThis question is answered on the computer.")
		}
		b.send(ctx, text, under, c)
	case "error":
		c.reason = "" // never cleared
		b.send(ctx, lang.Pick("⚠️ Errore · ", "⚠️ Error · ")+name(s)+"\n\n"+ev.Detail, nil, c)
	case "permission":
		b.send(ctx, lang.Pick("🔐 Permesso · ", "🔐 Permission · ")+name(s)+"\n"+who(ev.AgentType)+"\n"+ev.Detail+lang.Pick("\n\nA questo permesso si risponde sul computer.", "\n\nThis permission is answered on the computer."), nil, c)
	default:
		b.send(ctx, lang.Pick("✋ Aspetta te · ", "✋ Waiting for you · ")+name(s)+"\n"+who(ev.AgentType)+"\n"+ev.Detail, nil, c)
	}
}

func optionRows(n int) (rows [][]button) {
	for i := range n {
		if i%5 == 0 {
			rows = append(rows, nil)
		}
		number := fmt.Sprint(i + 1)
		rows[len(rows)-1] = append(rows[len(rows)-1], button{number, "option " + number})
	}
	return rows
}

// close ends the cards which picks: their buttons go, and note says how.
func (b *bridge) close(ctx context.Context, note string, which func(*card) bool) {
	type change struct {
		id   int64
		text string
	}
	var changes []change
	b.mu.Lock()
	for id, c := range b.cards {
		if !which(c) {
			continue
		}
		c.perm, c.reason, c.press, c.write = "", "", false, false
		c.text = cut(c.text, maxText-80) + "\n\n" + note
		changes = append(changes, change{id, c.text})
	}
	b.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, oneNotice)
	defer cancel()
	for _, ch := range changes {
		if err := b.bot.Edit(ctx, b.set.Chat, ch.id, ch.text); err != nil {
			log.Printf("telegram: message not updated: %v", err)
		}
	}
}

// ---- from the person to the service --------------------------------------------

func (b *bridge) answers(ctx context.Context) {
	var next int64
	told, pause := "", time.Second
	for ctx.Err() == nil {
		list, err := b.bot.Updates(ctx, next, pollFor)
		if err == nil && len(list) > 0 {
			// Telegram gives an update again until it is told it was taken. Tell
			// it before acting: after a crash a text is lost, never sent twice.
			after := list[len(list)-1].ID + 1
			if _, err = b.bot.Updates(ctx, after, 0); err == nil {
				next = after
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if err.Error() != told {
				told = err.Error()
				log.Printf("telegram: %v", err)
			}
			if refused(err, http.StatusUnauthorized) {
				pause = time.Minute // the token was revoked
			}
			var f *Failure
			if errors.As(err, &f) {
				pause = max(pause, f.After)
			}
			sleep(ctx, pause)
			pause = min(2*pause, time.Minute)
			continue
		}
		told, pause = "", time.Second
		for _, u := range list {
			b.update(ctx, u)
		}
	}
}

// mine reports whether m is in the paired chat, and from is the paired person.
func (b *bridge) mine(from *User, m *Message) bool {
	return from != nil && m != nil && m.Chat.Type == "private" && m.Chat.ID == b.set.Chat && from.ID == b.set.User
}

func (b *bridge) update(ctx context.Context, u Update) {
	switch {
	case u.Callback != nil && b.mine(&u.Callback.From, u.Callback.Message):
		note := b.pressed(ctx, u.Callback.Message.ID, u.Callback.Data)
		if err := b.bot.Told(ctx, u.Callback.ID, note); err != nil {
			log.Printf("telegram: %v", err)
		}
	case u.Message != nil && b.mine(u.Message.From, u.Message):
		b.message(ctx, u.Message)
	}
}

func (b *bridge) card(id int64) (card, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c := b.cards[id]; c != nil {
		return *c, true
	}
	return card{}, false
}

// pressed acts on a button and returns the note to show.
func (b *bridge) pressed(ctx context.Context, id int64, data string) string {
	c, ok := b.card(id)
	if !ok {
		return lang.Pick("Questo messaggio è vecchio: non fa più niente.", "This message is old: it does nothing any more.")
	}
	what, arg, _ := strings.Cut(data, " ")
	number := 0
	_, _ = fmt.Sscan(arg, &number)
	switch {
	case what == "allow" && c.perm != "" && c.allow, what == "deny" && c.perm != "":
		err := b.desk.Decide(ctx, c.perm, what == "allow")
		switch {
		case errors.Is(err, client.ErrClosed):
			return lang.Pick("Troppo tardi: non è più in attesa.", "Too late: no longer waiting.")
		case err != nil:
			log.Printf("telegram: decision not taken: %v", err)
			return lang.Pick("Non riuscito. Riprova.", "That didn't work. Try again.")
		case what == "allow":
			return lang.Pick("Approvato", "Approved")
		}
		return lang.Pick("Negato", "Denied")
	case what == "option" && c.press:
		r, err := b.desk.Choose(ctx, c.node, api.ChoiceRequest{Question: c.question, Detail: c.options, Option: number})
		if err != nil || r.Status != "sent" {
			return lang.Pick("Risposta non arrivata: guarda la sessione sul computer.", "The answer did not arrive: check the session on the computer.")
		}
		return fmt.Sprintf(lang.Pick("Scelto: %d", "Chosen: %d"), number)
	case what == "answer":
		return b.readOut(ctx, c)
	case what == "pick" && number >= 0 && number < len(c.picks):
		s, _ := b.find(ctx, c.picks[number], "")
		if !s.Capabilities.Send {
			b.send(ctx, name(s)+": "+whyNot(s.Capabilities.SendBlock), nil, nil)
			return ""
		}
		b.send(ctx, lang.Pick("✏️ Rispondi a questo messaggio per scrivere a ", "✏️ Reply to this message to write to ")+name(s)+".", &markup{ForceReply: true},
			&card{session: s.Key, node: s.RootID})
		return ""
	}
	return lang.Pick("Non è più in attesa.", "No longer waiting.")
}

// readOut sends a session's last answer, in a few messages at most.
func (b *bridge) readOut(ctx context.Context, c card) string {
	a, err := b.desk.Answer(ctx, c.node)
	if err != nil || strings.TrimSpace(a.Text) == "" {
		return lang.Pick("Nessuna risposta da leggere.", "No answer to read.")
	}
	s, _ := b.find(ctx, c.session, c.node)
	title := lang.Pick("💬 Ultima risposta · ", "💬 Last answer · ")
	if !a.Complete {
		title = lang.Pick("💬 Solo una parte della risposta · ", "💬 Only part of the answer · ")
	}
	rest := title + name(s) + "\n\n" + strings.TrimSpace(a.Text)
	for i := 0; i < 4 && rest != ""; i++ {
		var part string
		part, rest = split(rest, maxText-60)
		if i == 3 && rest != "" {
			part += lang.Pick("\n\n(continua sul computer)", "\n\n(continues on the computer)")
		}
		b.send(ctx, part, nil, &card{session: c.session, node: c.node})
	}
	return ""
}

func (b *bridge) message(ctx context.Context, m *Message) {
	say := func(text string) { b.send(ctx, text, nil, nil) }
	if m.ReplyTo != nil {
		b.reply(ctx, m, say)
		return
	}
	command, _, _ := strings.Cut(strings.TrimSpace(m.Text), " ")
	command, _, _ = strings.Cut(command, "@")
	switch strings.ToLower(command) {
	case "/start", "/aiuto", "/help":
		say(helpText())
	case "/sessioni", "/sessions":
		b.sessions(ctx)
	case "/pausa", "/pause", "/riprendi", "/resume":
		b.pause(strings.HasPrefix(strings.ToLower(command), "/pa"), say)
	default:
		say(lang.Pick("Non so a quale sessione mandarlo, quindi non l'ho mandato. Rispondi a un messaggio della sessione, o usa /sessioni.", "I don't know which session to send it to, so I didn't send it. Reply to a message from the session, or use /sessions."))
	}
}

func (b *bridge) pause(on bool, say func(string)) {
	b.mu.Lock()
	b.set.Paused = on
	set := b.set
	b.mu.Unlock()
	// Not if the computer has just unpaired this chat.
	if now, err := Load(b.file); err != nil || now.Chat != set.Chat || now.Token != set.Token {
		return
	}
	if err := Save(b.file, set); err != nil {
		log.Printf("telegram: %v", err)
	}
	if on {
		say(lang.Pick("Avvisi fermi. Con /riprendi tornano.", "Notices stopped. /resume brings them back."))
	} else {
		say(lang.Pick("Avvisi accesi.", "Notices on."))
	}
}

func (b *bridge) sessions(ctx context.Context) {
	t, err := b.desk.Tree(ctx)
	if err != nil {
		b.send(ctx, lang.Pick("Nidō non risponde. Riprova tra poco.", "Nidō is not answering. Try again shortly."), nil, nil)
		return
	}
	c, rows := &card{}, [][]button{}
	var text strings.Builder
	text.WriteString(lang.Pick("Sessioni aperte\n", "Open sessions\n"))
	for _, s := range t.Sessions {
		if s.Ended || len(s.Nodes) == 0 || len(c.picks) == 10 {
			continue
		}
		fmt.Fprintf(&text, "\n%d. %s: %s", len(c.picks)+1, name(s.Session), stateName(s.Nodes[0].State))
		rows = append(rows, []button{{cut(fmt.Sprintf(lang.Pick("Scrivi a %d. %s", "Write to %d. %s"), len(c.picks)+1, s.Folder), 60), fmt.Sprint("pick ", len(c.picks))}})
		c.picks = append(c.picks, s.Key)
	}
	if len(c.picks) == 0 {
		b.send(ctx, lang.Pick("Nessuna sessione aperta.", "No open sessions."), nil, nil)
		return
	}
	b.send(ctx, text.String(), &markup{Rows: rows}, c)
}

// reply delivers a text to the session of the message it answers, and says
// whether it arrived. Anything uncertain is not sent.
func (b *bridge) reply(ctx context.Context, m *Message, say func(string)) {
	c, ok := b.card(m.ReplyTo.ID)
	switch {
	case !ok || c.session == "":
		say(lang.Pick("Non so più a quale sessione si riferisce, quindi non l'ho mandato. Usa /sessioni.", "I no longer know which session this is about, so I didn't send it. Use /sessions."))
		return
	case strings.TrimSpace(m.Text) == "":
		say(lang.Pick("Posso mandare solo testo.", "I can only send text."))
		return
	case len(m.Text) > 4000:
		say(lang.Pick("È troppo lungo: non l'ho mandato. Il massimo è 4000 byte.", "Too long: I didn't send it. The maximum is 4000 bytes."))
		return
	case b.bot.now().Sub(time.Unix(m.Date, 0)) > tooLate:
		say(lang.Pick("Questo messaggio mi è arrivato tardi, quindi non l'ho mandato. Se serve ancora, riscrivilo.", "This message reached me late, so I didn't send it. If you still need it, write it again."))
		return
	}
	s, _ := b.find(ctx, c.session, c.node)
	if c.write {
		r, err := b.desk.Choose(ctx, c.node, api.ChoiceRequest{Question: c.question, Detail: c.options, Text: m.Text})
		if err != nil || r.Status != "sent" {
			say(lang.Pick("Risposta non arrivata: guarda la sessione sul computer.", "The answer did not arrive: check the session on the computer."))
			return
		}
		say(lang.Pick("Consegnato a ", "Delivered to ") + name(s) + ".")
		return
	}
	if !s.Capabilities.Send {
		say(lang.Pick("Non mandato. ", "Not sent. ") + name(s) + ": " + whyNot(s.Capabilities.SendBlock))
		return
	}
	r, err := b.desk.Text(ctx, s.RootID, m.Text)
	switch {
	case err == nil && r.Status == "sent":
		say(lang.Pick("Consegnato a ", "Delivered to ") + name(s) + ".")
	case err != nil && !errors.Is(err, client.ErrClosed), r.Fallback == api.FallbackCheck:
		say(lang.Pick("Non so se è arrivato: guarda la sessione prima di mandarlo di nuovo.", "I don't know whether it arrived: check the session before sending it again."))
	default:
		say(lang.Pick("Non mandato: ", "Not sent: ") + name(s) + lang.Pick(" adesso non può ricevere messaggi.", " can't take messages right now."))
	}
}
