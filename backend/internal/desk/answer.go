package desk

// Nidō: the whole final answer of a node and what the deck
// can do with a session (contract 1.1, docs/desk-protocol.md).

import (
	"net/http"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/webio"
	"github.com/iamstedes/nido/backend/internal/desk/wording"
)

// capabilities are what the deck can do with the session now, but direct
// send: Desk.capabilities adds it (sessions started with agentctl run).
func (s *session) capabilities() api.Capabilities {
	c := api.Capabilities{Status: !s.Ended, Focus: s.PID != 0 && !s.Ended, Copy: true} // ended: its process is gone
	if s.Surface == api.SurfaceCloud {
		c.Focus = false // its process here only runs commands: it has no window
	}
	for _, n := range s.nodes {
		if n.answer != "" || n.LastMessage != "" {
			c.Answer = true
			break
		}
	}
	return c
}

// capabilities adds direct send: a live session one `agentctl run` holds, or
// else one with an inbox of its own, with no tool approval or question waiting.
// The caller holds d.mu.
func (d *Desk) capabilities(s *session) api.Capabilities {
	c := s.capabilities()
	switch _, err := d.runs.target(s.Key); {
	case s.Ended:
		c.SendBlock = api.BlockEnded
	case s.Surface == api.SurfaceCloud:
		c.SendBlock = api.BlockCloud
	case err != nil && !d.hasInbox(s):
		c.SendBlock = blockOf(err)
	case d.awaitingAnswer(s):
		c.SendBlock = api.BlockWaiting
	case err != nil && holdsMessages(s):
		c.SendBlock = api.BlockBypass
	default:
		c.Send = true
		if err != nil {
			c.SendVia = api.ViaInbox
		}
	}
	if !s.Ended && s.Surface != api.SurfaceCloud && d.runs.sendable(s.Key) {
		c.Choose, c.ChooseText = d.choosable(s)
	}
	return c
}

// choosable: the session has a question with options waiting and nothing else that the same key
// could answer (choiceBlock, asked with the question's own text and its first option); and whether
// that question also takes the person's own words. The caller holds d.mu.
func (d *Desk) choosable(s *session) (option, text bool) {
	for _, n := range s.nodes {
		if n.State == api.NeedsAttention && n.Attention != nil && n.Attention.Kind == "question" {
			c := api.ChoiceRequest{Question: n.Attention.Title, Detail: n.Attention.Detail, Option: 1}
			if d.choiceBlock(s, n.ID, c) != "" {
				return false, false
			}
			c.Option, c.Text = 0, "x"
			return true, d.choiceBlock(s, n.ID, c) == ""
		}
	}
	return false, false
}

// answer is node id's last final answer (the caller holds d.mu).
func (d *Desk) answer(id string) (api.Answer, bool) {
	_, n := d.find(id)
	if n == nil {
		return api.Answer{}, false
	}
	a := api.Answer{NodeID: id, Source: api.AnswerNone}
	switch {
	case n.answer != "":
		a.Text, a.Complete, a.Source = n.answer, !n.answerCut, api.AnswerHook
		at := n.answerAt
		a.At = &at
	case n.LastMessage != "":
		a.Text, a.Source = n.LastMessage, api.AnswerPreview
	}
	a.Plain = wording.Plain(a.Text)
	return a, true
}

// nodeGet is GET /desk/v1/nodes/{id}/answer (node ids hold "/").
func (d *Desk) nodeGet(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutSuffix(r.PathValue("id"), "/answer")
	if !ok {
		webio.Fail(w, http.StatusNotFound, "unknown action")
		return
	}
	d.mu.Lock()
	a, ok := d.answer(id)
	d.mu.Unlock()
	if !ok {
		webio.Fail(w, http.StatusNotFound, "unknown node "+id)
		return
	}
	webio.JSON(w, http.StatusOK, a)
}
