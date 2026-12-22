//! Turns a voice `Command` into actions for the app, following the pilot
//! (docs/VOICE-PILOT.md):
//!
//! - **status** and **readback of the last answer** are separate actions;
//!   a readback of `lastMessage` says it is only a preview;
//! - **dictated text becomes a draft** with its recipient, which the app
//!   shows editable; it is sent only on an explicit "invia"/"conferma" (or
//!   the app's button, `send_draft`), and only to that recipient. If the
//!   recipient is gone or was never chosen, the draft stays and the user is
//!   asked to select one: nothing goes to the foreground window;
//! - **approvals by voice** ("approva", "nega", "approva tutto") are
//!   post-pilot: off unless `RouterConfig::voice_approvals` is set. Dictation
//!   never approves anything.

use crate::commands::Command;
use crate::italian;
use crate::readout::{self, Matches, NodeView};
use crate::templates::{Templates, Vars};
use crate::types::{Answer, Decision, PermissionRequest, PermissionState};
use serde::{Deserialize, Serialize};
use std::time::{Duration, Instant};

/// What the app knows when a command arrives.
#[derive(Debug, Clone, Copy)]
pub struct Context<'a> {
    /// The node selected on the deck, if any.
    pub selected_node: Option<&'a str>,
    /// The nodes of the latest `tree` (`readout::nodes_from_tree`).
    pub nodes: &'a [NodeView],
    /// Open permission requests (`Tree.permissions`), oldest first.
    pub permissions: &'a [PermissionRequest],
}

/// Router options. Loadable from TOML or JSON.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct RouterConfig {
    /// Post-pilot: let "approva", "nega" and "approva tutto" decide permissions.
    pub voice_approvals: bool,
}

/// Dictated text waiting for an explicit send.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Draft {
    pub text: String,
    /// The recipient; `None` until one is selected.
    pub node_id: Option<String>,
}

/// Something for the app to do.
#[derive(Debug, Clone, PartialEq)]
pub enum Action {
    /// Show (or update) the editable draft with its recipient. Nothing is sent.
    Draft(Draft),
    /// The draft was discarded: hide it.
    DraftDiscarded,
    /// The user confirmed: `POST /desk/v1/nodes/{node_id}/text`. Only the app
    /// knows whether it arrived ("sent" or a declared clipboard fallback).
    SendText {
        node_id: String,
        text: String,
    },
    /// Say a status (`node_ids`: who it is about, for the "speaking" animation).
    Status {
        text: String,
        node_ids: Vec<String>,
    },
    /// Several sessions fit: highlight them and let the user pick one.
    ChooseSession {
        node_ids: Vec<String>,
    },
    /// Fetch the node's answer (`GET /desk/v1/nodes/{node_id}/answer`), then
    /// read it with `Router::readback`. Status and readback stay separate.
    ReadAnswer {
        node_id: String,
    },
    /// Read an answer aloud (stoppable with "stop"). `preview`: it is not
    /// the whole final answer (only `lastMessage`, or cut).
    Readback {
        node_id: String,
        text: String,
        preview: bool,
    },
    /// Stop what is being said (`service::Input::Skip`).
    StopSpeaking,
    /// `POST /desk/v1/permissions/{request_id}` (only with `voice_approvals`).
    Decide {
        request_id: String,
        node_id: String,
        decision: Decision,
    },
    /// `POST /desk/v1/nodes/{node_id}/focus-target`, then focus.
    Focus {
        node_id: String,
    },
    Mute(Option<Duration>),
    Unmute,
    Repeat,
    /// Say this (a reply: `service::Input::Reply`).
    Say(String),
}

/// How long "approva tutto" waits for "conferma".
pub const CONFIRM_WINDOW: Duration = Duration::from_secs(15);

#[derive(Debug, Clone)]
pub struct Router {
    templates: Templates,
    cfg: RouterConfig,
    pending_all: Option<(Vec<String>, Instant)>,
    draft: Option<Draft>,
}

impl Router {
    pub fn new(templates: Templates) -> Self {
        Self::with_config(templates, RouterConfig::default())
    }

    pub fn with_config(templates: Templates, cfg: RouterConfig) -> Self {
        Router { templates, cfg, pending_all: None, draft: None }
    }

    pub fn config(&self) -> &RouterConfig {
        &self.cfg
    }

    pub fn set_config(&mut self, cfg: RouterConfig) {
        if !cfg.voice_approvals {
            self.pending_all = None;
        }
        self.cfg = cfg;
    }

    /// Whether "approva tutto" is waiting for a confirmation.
    pub fn awaiting_confirmation(&self, now: Instant) -> bool {
        self.pending_all.as_ref().is_some_and(|(_, t)| now.duration_since(*t) < CONFIRM_WINDOW)
    }

    /// The pending draft, if any.
    pub fn draft(&self) -> Option<&Draft> {
        self.draft.as_ref()
    }

    /// The user edited the draft in the app.
    pub fn edit_draft(&mut self, text: impl Into<String>) {
        if let Some(d) = &mut self.draft {
            d.text = text.into();
        }
    }

    /// The user picked (or cleared) the draft's recipient in the app.
    pub fn retarget_draft(&mut self, node_id: Option<String>) {
        if let Some(d) = &mut self.draft {
            d.node_id = node_id;
        }
    }

    pub fn discard_draft(&mut self) {
        self.draft = None;
    }

    /// Puts a draft back (or starts one typed in the app): after a send that
    /// did not deliver (`fallback`, an error, a recipient gone), the text stays.
    pub fn set_draft(&mut self, draft: Draft) {
        self.draft = Some(draft);
    }

    /// The readback of `node_id`'s answer: `answer` as the daemon gave it, or
    /// `None` when it could not be fetched (the tree's preview is read then).
    pub fn readback(&self, ctx: &Context, node_id: &str, answer: Option<&Answer>) -> Action {
        match ctx.nodes.iter().find(|n| n.node_id == node_id) {
            Some(n) => {
                let (text, preview) = readout::readback_for(&self.templates, n, answer);
                Action::Readback { node_id: n.node_id.clone(), text, preview }
            }
            None => self.say("nessun_nodo"),
        }
    }

    /// The app's "Invia" button: same rules as saying "invia".
    pub fn send_draft(&mut self, ctx: &Context) -> Vec<Action> {
        let Some(mut d) = self.draft.take() else { return vec![self.say("nessuna_bozza")] };
        if d.text.trim().is_empty() {
            return vec![self.say("nessuna_bozza")];
        }
        match d.node_id.clone() {
            Some(n) if ctx.nodes.iter().any(|x| x.node_id == n) => {
                vec![Action::SendText { node_id: n, text: d.text }]
            }
            Some(_) => {
                // Gone: keep the text, ask for a new recipient.
                d.node_id = None;
                self.draft = Some(d.clone());
                vec![Action::Draft(d), self.say("destinatario_sparito")]
            }
            None => {
                self.draft = Some(d.clone());
                vec![Action::Draft(d), self.say("bozza_senza_destinatario")]
            }
        }
    }

    fn say(&self, key: &str) -> Action {
        Action::Say(self.templates.reply(key, &Vars::new()))
    }

    fn agent_of(&self, ctx: &Context, node_id: &str) -> String {
        ctx.nodes
            .iter()
            .find(|n| n.node_id == node_id)
            .map(|n| self.templates.agent_name(n.role, &n.agent_type, &n.folder))
            .unwrap_or_else(|| "l'agente selezionato".to_string())
    }

    /// The open request an approval is about: the selected node's oldest, or
    /// the only one open when nothing is selected.
    fn target<'a>(&self, ctx: &Context<'a>) -> Result<&'a PermissionRequest, Action> {
        let open: Vec<&PermissionRequest> =
            ctx.permissions.iter().filter(|p| p.state == PermissionState::Open).collect();
        match ctx.selected_node {
            Some(n) => open.into_iter().find(|p| p.node_id == n).ok_or_else(|| self.say("nessun_permesso")),
            None => match open.as_slice() {
                [] => Err(self.say("nessun_permesso")),
                [one] => Ok(one),
                _ => Err(self.say("nessun_nodo")),
            },
        }
    }

    /// The node for focus: the selected one, or the node of the only open request.
    fn focus_node<'a>(&self, ctx: &Context<'a>) -> Option<&'a str> {
        ctx.selected_node.or_else(|| {
            let mut open = ctx.permissions.iter().filter(|p| p.state == PermissionState::Open);
            match (open.next(), open.next()) {
                (Some(p), None) => Some(p.node_id.as_str()),
                _ => None,
            }
        })
    }

    pub fn route(&mut self, cmd: Command, ctx: &Context, now: Instant) -> Vec<Action> {
        if !matches!(cmd, Command::Confirm | Command::Cancel) {
            self.pending_all = None;
        }
        let approval = matches!(cmd, Command::Approve | Command::Deny { .. } | Command::ApproveAll);
        if approval && !self.cfg.voice_approvals {
            return vec![self.say("approvazioni_spente")];
        }
        match cmd {
            Command::Text(text) => {
                // A subagent cannot take a prompt: the draft is for its main agent.
                let node_id = ctx.selected_node.map(|n| readout::recipient_of(ctx.nodes, n).to_string());
                let d = Draft { text, node_id: node_id.clone() };
                self.draft = Some(d.clone());
                let reply = match &node_id {
                    Some(n) => {
                        let mut v = Vars::new();
                        v.insert("agente", self.agent_of(ctx, n));
                        Action::Say(self.templates.reply("bozza_pronta", &v))
                    }
                    None => self.say("bozza_senza_destinatario"),
                };
                vec![Action::Draft(d), reply]
            }
            Command::Send => self.send_draft(ctx),
            Command::Status { query } => match readout::find(ctx.nodes, ctx.selected_node, query.as_deref()) {
                Matches::Several(list) => {
                    let text = self.templates.status_for(&Matches::Several(list.clone()), query.as_deref());
                    let node_ids: Vec<String> = list.iter().map(|n| n.node_id.clone()).collect();
                    vec![
                        Action::ChooseSession { node_ids: node_ids.clone() },
                        Action::Status { text, node_ids: vec![] },
                    ]
                }
                m => {
                    let node_ids = match &m {
                        Matches::One(n) => vec![n.node_id.clone()],
                        _ => vec![],
                    };
                    vec![Action::Status { text: self.templates.status_for(&m, query.as_deref()), node_ids }]
                }
            },
            Command::ReadLast => match ctx.selected_node.and_then(|id| ctx.nodes.iter().find(|n| n.node_id == id)) {
                Some(n) => vec![Action::ReadAnswer { node_id: n.node_id.clone() }],
                None => vec![self.say("nessun_nodo")],
            },
            Command::Stop => vec![Action::StopSpeaking],
            Command::Approve => match self.target(ctx) {
                Ok(p) => vec![
                    Action::Decide {
                        request_id: p.id.clone(),
                        node_id: p.node_id.clone(),
                        decision: Decision::voice_allow(),
                    },
                    self.say("approvato"),
                ],
                Err(a) => vec![a],
            },
            Command::Deny { message } => match self.target(ctx) {
                Ok(p) => vec![
                    Action::Decide {
                        request_id: p.id.clone(),
                        node_id: p.node_id.clone(),
                        decision: Decision::voice_deny(message),
                    },
                    self.say("negato"),
                ],
                Err(a) => vec![a],
            },
            Command::ApproveAll => {
                let ids: Vec<String> =
                    ctx.permissions.iter().filter(|p| p.state == PermissionState::Open).map(|p| p.id.clone()).collect();
                if ids.is_empty() {
                    return vec![self.say("nessun_permesso")];
                }
                let mut v = Vars::new();
                v.insert("numero", italian::number(ids.len() as u64));
                self.pending_all = Some((ids, now));
                vec![Action::Say(self.templates.reply("conferma_tutto", &v))]
            }
            Command::Confirm => {
                let pending = self.pending_all.take().filter(|(_, t)| now.duration_since(*t) < CONFIRM_WINDOW);
                if let Some((ids, _)) = pending {
                    // Only those still open: some may have closed while waiting.
                    let mut out: Vec<Action> = ctx
                        .permissions
                        .iter()
                        .filter(|p| p.state == PermissionState::Open && ids.contains(&p.id))
                        .map(|p| Action::Decide {
                            request_id: p.id.clone(),
                            node_id: p.node_id.clone(),
                            decision: Decision::voice_allow(),
                        })
                        .collect();
                    out.push(if out.is_empty() { self.say("nessun_permesso") } else { self.say("approvato") });
                    return out;
                }
                if self.draft.is_some() {
                    return self.send_draft(ctx);
                }
                vec![self.say("niente_da_confermare")]
            }
            Command::Cancel => {
                if self.pending_all.take().is_some() {
                    vec![self.say("annullato")]
                } else if self.draft.take().is_some() {
                    vec![Action::DraftDiscarded, self.say("bozza_annullata")]
                } else {
                    vec![]
                }
            }
            Command::Focus => match self.focus_node(ctx) {
                Some(n) => vec![Action::Focus { node_id: n.to_string() }],
                None => vec![self.say("nessun_nodo")],
            },
            Command::Silence { duration } => {
                let reply = match duration {
                    Some(d) => {
                        let mut v = Vars::new();
                        v.insert("durata", italian::duration(d.as_millis() as i64));
                        Action::Say(self.templates.reply("silenzio", &v))
                    }
                    None => self.say("silenzio_fino_a_nuovo_ordine"),
                };
                // Mute first: the reply still gets through it.
                vec![Action::Mute(duration), reply]
            }
            Command::Unmute => vec![Action::Unmute, self.say("voce_riattivata")],
            Command::Repeat => vec![Action::Repeat],
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::commands::parse;
    use crate::readout::NodeState;
    use crate::types::{AnswerSource, DecisionBy, DecisionKind, Harness, Role};

    fn perm(id: &str, node: &str) -> PermissionRequest {
        PermissionRequest {
            id: id.into(),
            node_id: node.into(),
            session_key: "claude:s1".into(),
            harness: Harness::Claude,
            tool: "Bash".into(),
            title: "eseguire questo comando?".into(),
            detail: "npm test".into(),
            context: "".into(),
            created_at: "2026-12-10T14:34:35Z".into(),
            expires_at: "2026-12-10T14:35:20Z".into(),
            state: PermissionState::Open,
            decided_by: None,
        }
    }

    fn node(id: &str, depth: u32, role: Role, state: NodeState, last: Option<&str>) -> NodeView {
        NodeView {
            node_id: id.into(),
            session_key: id.split('/').next().unwrap().into(),
            harness: Some(Harness::Claude),
            folder: "checkout-api".into(),
            session_title: "Fix refresh token race".into(),
            title: format!("compito {id}"),
            role,
            agent_type: "general-purpose".into(),
            depth,
            state,
            last_message: last.map(String::from),
        }
    }

    fn nodes() -> Vec<NodeView> {
        vec![
            node("claude:s1", 0, Role::Main, NodeState::Working, Some("Sto correggendo la race.")),
            node("claude:s1/a", 1, Role::Coder, NodeState::NeedsAttention, None),
            node("claude:s1/b", 1, Role::Reviewer, NodeState::Completed, Some("Ok, nessun problema.")),
            node("claude:s2", 0, Role::Main, NodeState::Idle, None),
        ]
    }

    fn approvals_on() -> Router {
        Router::with_config(Templates::italian(), RouterConfig { voice_approvals: true })
    }

    fn run(r: &mut Router, said: &str, sel: Option<&str>, perms: &[PermissionRequest]) -> Vec<Action> {
        let ns = nodes();
        run_with(r, said, sel, &ns, perms)
    }

    fn run_with(
        r: &mut Router,
        said: &str,
        sel: Option<&str>,
        ns: &[NodeView],
        perms: &[PermissionRequest],
    ) -> Vec<Action> {
        let cmd = parse(said).expect("a command");
        r.route(cmd, &Context { selected_node: sel, nodes: ns, permissions: perms }, Instant::now())
    }

    #[test]
    fn approvals_are_off_by_default() {
        let mut r = Router::new(Templates::italian());
        let perms = [perm("pr_1", "claude:s1/a")];
        let off = vec![Action::Say("Le approvazioni a voce non sono attive: rispondi dal deck.".into())];
        for said in ["approva", "nega", "nega perché no", "approva tutto"] {
            assert_eq!(run(&mut r, said, Some("claude:s1/a"), &perms), off, "{said}");
        }
        // "conferma" after a refused "approva tutto" confirms nothing.
        assert_eq!(run(&mut r, "conferma", None, &perms), vec![Action::Say("Non c'è niente da confermare.".into())]);
    }

    #[test]
    fn dictation_makes_a_draft_and_sends_only_on_confirmation() {
        let mut r = Router::new(Templates::italian());
        let out = run(&mut r, "aggiungi anche il test per il logout", Some("claude:s1"), &[]);
        let d = Draft { text: "Aggiungi anche il test per il logout".into(), node_id: Some("claude:s1".into()) };
        assert_eq!(out[0], Action::Draft(d.clone()));
        assert_eq!(
            out[1],
            Action::Say("Bozza per l'agente principale di checkout api. Controllala e di' invia.".into())
        );
        assert!(!out.iter().any(|a| matches!(a, Action::SendText { .. })), "nothing sent yet");
        assert_eq!(r.draft(), Some(&d));

        // The app edits it, then the user says "invia".
        r.edit_draft("Aggiungi il test per il logout, per favore");
        let out = run(&mut r, "invia", Some("claude:s2"), &[]);
        assert_eq!(
            out,
            vec![Action::SendText {
                node_id: "claude:s1".into(),
                text: "Aggiungi il test per il logout, per favore".into()
            }],
            "goes to the draft's recipient, not to what is selected now"
        );
        assert!(r.draft().is_none());
        assert_eq!(
            run(&mut r, "invia", Some("claude:s1"), &[]),
            vec![Action::Say("Non c'è nessuna bozza da inviare.".into())]
        );
    }

    #[test]
    fn a_draft_without_a_recipient_waits() {
        let mut r = Router::new(Templates::italian());
        let out = run(&mut r, "rilancia i test", None, &[]);
        assert_eq!(out[0], Action::Draft(Draft { text: "Rilancia i test".into(), node_id: None }));
        // "conferma" does not send it anywhere.
        let out = run(&mut r, "conferma", None, &[]);
        assert_eq!(out[0], Action::Draft(Draft { text: "Rilancia i test".into(), node_id: None }));
        assert_eq!(
            out[1],
            Action::Say("Ho preparato la bozza, ma non so a chi mandarla: seleziona il destinatario.".into())
        );
        r.retarget_draft(Some("claude:s2".into()));
        let ns = nodes();
        let out = r.send_draft(&Context { selected_node: None, nodes: &ns, permissions: &[] });
        assert_eq!(out, vec![Action::SendText { node_id: "claude:s2".into(), text: "Rilancia i test".into() }]);
    }

    #[test]
    fn a_vanished_recipient_keeps_the_draft() {
        let mut r = Router::new(Templates::italian());
        run(&mut r, "rilancia i test", Some("claude:s2"), &[]);
        let gone: Vec<NodeView> = nodes().into_iter().filter(|n| n.node_id != "claude:s2").collect();
        let out = run_with(&mut r, "invia", Some("claude:s1"), &gone, &[]);
        assert_eq!(out[0], Action::Draft(Draft { text: "Rilancia i test".into(), node_id: None }));
        assert_eq!(out[1], Action::Say("Il destinatario non c'è più. Tengo la bozza: selezionalo di nuovo.".into()));
        assert!(r.draft().is_some());
        // "annulla" drops it.
        assert_eq!(
            run(&mut r, "annulla", None, &[]),
            vec![Action::DraftDiscarded, Action::Say("Bozza annullata.".into())]
        );
        assert!(r.draft().is_none());
    }

    #[test]
    fn status_and_readback_are_separate() {
        let mut r = Router::new(Templates::italian());
        assert_eq!(
            run(&mut r, "a che punto siamo?", Some("claude:s1/a"), &[]),
            vec![Action::Status {
                text: "Il programmatore di checkout api aspetta te: compito a.".into(),
                node_ids: vec!["claude:s1/a".into()]
            }]
        );
        // Two sessions of the same project: the user is asked which.
        let out = run(&mut r, "a che punto siamo con il checkout?", None, &[]);
        assert_eq!(out[0], Action::ChooseSession { node_ids: vec!["claude:s1".into(), "claude:s2".into()] });
        assert!(matches!(&out[1], Action::Status { text, .. } if text.ends_with("Quale intendi?")));

        let out = run(&mut r, "leggi l'ultima risposta", Some("claude:s1/b"), &[]);
        assert_eq!(out, vec![Action::ReadAnswer { node_id: "claude:s1/b".into() }]);
        let ns = nodes();
        let ctx = Context { selected_node: None, nodes: &ns, permissions: &[] };
        // Daemon not reachable: the tree's preview, said as such.
        assert_eq!(
            r.readback(&ctx, "claude:s1/b", None),
            Action::Readback {
                node_id: "claude:s1/b".into(),
                text: "Ho solo un'anteprima dell'ultima risposta del revisore di checkout api. Ok, nessun problema."
                    .into(),
                preview: true
            }
        );
        // The whole final answer from GET …/answer.
        let full = Answer {
            node_id: "claude:s1/b".into(),
            text: "## Fatto\n\nTutto ok.".into(),
            plain: "Fatto\nTutto ok.".into(),
            complete: true,
            source: AnswerSource::Hook,
            at: None,
        };
        assert!(matches!(
            r.readback(&ctx, "claude:s1/b", Some(&full)),
            Action::Readback { preview: false, ref text, .. } if text.starts_with("Ultima risposta del revisore") && text.contains("Tutto ok.")
        ));
        // Only a preview, or cut: said as such.
        let cut = Answer { complete: false, ..full.clone() };
        assert!(matches!(
            r.readback(&ctx, "claude:s1/b", Some(&cut)),
            Action::Readback { preview: true, ref text, .. } if text.starts_with("Ho solo un'anteprima")
        ));
        let prev = Answer { source: AnswerSource::Preview, ..full.clone() };
        assert!(matches!(r.readback(&ctx, "claude:s1/b", Some(&prev)), Action::Readback { preview: true, .. }));
        // No answer yet, even if the tree has an older preview.
        let none = Answer { text: "".into(), plain: "".into(), complete: true, source: AnswerSource::None, ..full };
        assert!(matches!(
            r.readback(&ctx, "claude:s1/b", Some(&none)),
            Action::Readback { preview: false, ref text, .. } if text.ends_with("non ha ancora una risposta da leggere.")
        ));
        assert!(matches!(
            r.readback(&ctx, "claude:s1/a", None),
            Action::Readback { preview: false, ref text, .. } if text.ends_with("non ha ancora una risposta da leggere.")
        ));
        assert_eq!(r.readback(&ctx, "claude:gone", None), Action::Say("Prima seleziona un agente.".into()));
        assert_eq!(run(&mut r, "leggi", None, &[]), vec![Action::Say("Prima seleziona un agente.".into())]);
        assert_eq!(run(&mut r, "stop", None, &[]), vec![Action::StopSpeaking]);
    }

    #[test]
    fn approve_goes_to_the_selected_nodes_request() {
        let perms = [perm("pr_1", "claude:s1/a"), perm("pr_2", "claude:s1/b")];
        let out = run(&mut approvals_on(), "approva", Some("claude:s1/b"), &perms);
        assert_eq!(
            out[0],
            Action::Decide {
                request_id: "pr_2".into(),
                node_id: "claude:s1/b".into(),
                decision: Decision { decision: DecisionKind::Allow, message: None, by: Some(DecisionBy::Voice) }
            }
        );
        assert_eq!(out[1], Action::Say("Approvato.".into()));
    }

    #[test]
    fn deny_carries_the_reason() {
        let perms = [perm("pr_1", "claude:s1/a")];
        let out = run(&mut approvals_on(), "nega, non eseguire i test adesso", Some("claude:s1/a"), &perms);
        let Action::Decide { decision, .. } = &out[0] else { panic!("{out:?}") };
        assert_eq!(
            serde_json::to_string(decision).unwrap(),
            r#"{"decision":"deny","message":"Non eseguire i test adesso","by":"voice"}"#
        );
    }

    #[test]
    fn without_a_permission_target() {
        let mut r = approvals_on();
        let none = vec![Action::Say("Non c'è nessun permesso aperto.".into())];
        assert_eq!(run(&mut r, "approva", Some("claude:s1/a"), &[]), none);
        let perms = [perm("pr_1", "claude:s1/a"), perm("pr_2", "claude:s1/b")];
        assert_eq!(run(&mut r, "approva", None, &perms), vec![Action::Say("Prima seleziona un agente.".into())]);
        assert_eq!(run(&mut r, "approva", Some("claude:s2"), &perms), none);
        let out = run(&mut r, "approva", None, &perms[..1]);
        assert!(matches!(&out[0], Action::Decide { request_id, .. } if request_id == "pr_1"));
        let mut closed = perm("pr_3", "claude:s2");
        closed.state = PermissionState::Expired;
        assert_eq!(run(&mut r, "approva", Some("claude:s2"), &[closed]), none);
    }

    #[test]
    fn approve_all_asks_and_confirms() {
        let mut r = approvals_on();
        let perms = [perm("pr_1", "claude:s1/a"), perm("pr_2", "claude:s1/b"), perm("pr_3", "claude:s2")];
        assert_eq!(
            run(&mut r, "approva tutto", None, &perms),
            vec![Action::Say("Approvo tre permessi? Di' conferma oppure annulla.".into())]
        );
        assert!(r.awaiting_confirmation(Instant::now()));
        let still = [perms[0].clone(), perms[2].clone()];
        let out = run(&mut r, "conferma", None, &still);
        let ids: Vec<&str> = out
            .iter()
            .filter_map(|a| if let Action::Decide { request_id, .. } = a { Some(request_id.as_str()) } else { None })
            .collect();
        assert_eq!(ids, vec!["pr_1", "pr_3"]);
        assert_eq!(out.last(), Some(&Action::Say("Approvato.".into())));
        assert_eq!(run(&mut r, "conferma", None, &still), vec![Action::Say("Non c'è niente da confermare.".into())]);
    }

    #[test]
    fn approve_all_can_be_cancelled_or_expire() {
        let mut r = approvals_on();
        let perms = [perm("pr_1", "claude:s1/a")];
        run(&mut r, "approva tutto", None, &perms);
        assert_eq!(run(&mut r, "annulla", None, &perms), vec![Action::Say("Annullato.".into())]);
        assert_eq!(run(&mut r, "annulla", None, &perms), vec![]);

        let t0 = Instant::now();
        let ns = nodes();
        let ctx = Context { selected_node: None, nodes: &ns, permissions: &perms };
        r.route(Command::ApproveAll, &ctx, t0);
        let late = r.route(Command::Confirm, &ctx, t0 + CONFIRM_WINDOW + Duration::from_secs(1));
        assert_eq!(late, vec![Action::Say("Non c'è niente da confermare.".into())]);
        r.route(Command::ApproveAll, &ctx, t0);
        r.route(Command::Repeat, &ctx, t0);
        assert!(!r.awaiting_confirmation(t0));
        // Turning approvals off drops a pending one.
        r.route(Command::ApproveAll, &ctx, t0);
        r.set_config(RouterConfig::default());
        assert!(!r.awaiting_confirmation(t0));
    }

    #[test]
    fn focus_and_silence() {
        let mut r = Router::new(Templates::italian());
        let perms = [perm("pr_1", "claude:s1/a")];
        assert_eq!(
            run(&mut r, "porta in primo piano", Some("claude:s2"), &perms),
            vec![Action::Focus { node_id: "claude:s2".into() }]
        );
        assert_eq!(run(&mut r, "primo piano", None, &perms), vec![Action::Focus { node_id: "claude:s1/a".into() }]);
        assert_eq!(run(&mut r, "focus", None, &[]), vec![Action::Say("Prima seleziona un agente.".into())]);
        assert_eq!(
            run(&mut r, "silenzio per cinque minuti", None, &[]),
            vec![
                Action::Mute(Some(Duration::from_secs(300))),
                Action::Say("Va bene, silenzio per cinque minuti.".into())
            ]
        );
        assert_eq!(
            run(&mut r, "silenzio", None, &[]),
            vec![Action::Mute(None), Action::Say("Va bene, silenzio.".into())]
        );
        assert_eq!(
            run(&mut r, "riattiva la voce", None, &[]),
            vec![Action::Unmute, Action::Say("Voce riattivata.".into())]
        );
        assert_eq!(run(&mut r, "ripeti", None, &[]), vec![Action::Repeat]);
    }

    #[test]
    fn config_from_toml() {
        let c: RouterConfig = toml::from_str("voice_approvals = true").unwrap();
        assert!(c.voice_approvals);
        assert!(!RouterConfig::default().voice_approvals);
    }

    #[test]
    fn dictation_with_a_subagent_selected_goes_to_its_main_agent() {
        let mut r = Router::new(Templates::italian());
        let out = run(&mut r, "scrivi: aggiungi il test del logout", Some("claude:s1/a"), &[]);
        assert_eq!(
            out[0],
            Action::Draft(Draft { text: "Aggiungi il test del logout".into(), node_id: Some("claude:s1".into()) })
        );
        // Said and shown: the main agent, not the subagent.
        assert!(matches!(&out[1], Action::Say(t) if t.contains("agente principale")), "{out:?}");
        // The main agent itself, and a node unknown to the tree, are left as they are.
        let out = run(&mut r, "scrivi: ciao", Some("claude:s1"), &[]);
        assert!(matches!(&out[0], Action::Draft(d) if d.node_id.as_deref() == Some("claude:s1")));
        let out = run(&mut r, "scrivi: ciao", Some("claude:altro/x"), &[]);
        assert!(matches!(&out[0], Action::Draft(d) if d.node_id.as_deref() == Some("claude:altro/x")));
        // Status still speaks of the subagent.
        let out = run(&mut r, "a che punto siamo?", Some("claude:s1/a"), &[]);
        assert!(matches!(&out[0], Action::Status { node_ids, .. } if node_ids == &vec!["claude:s1/a".to_string()]));
    }
}
