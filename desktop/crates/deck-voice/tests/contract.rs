//! The JSON examples in docs/desk-protocol.md must deserialize into our types,
//! and unknown fields must be rejected.

use deck_voice::types::{
    Answer, AnswerSource, Decision, DecisionBy, DecisionKind, JournalEvent, JournalKind, PermissionRequest,
    PermissionState, Role,
};
use std::path::PathBuf;

fn protocol_doc() -> String {
    let path = PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../../../docs/desk-protocol.md");
    std::fs::read_to_string(&path).unwrap_or_else(|e| panic!("reading {}: {e}", path.display()))
}

/// The ```json blocks that follow `<!-- example: <name> -->`.
fn examples(doc: &str, name: &str) -> Vec<String> {
    let marker = format!("<!-- example: {name} -->");
    let mut out = Vec::new();
    let mut rest = doc;
    while let Some(i) = rest.find(&marker) {
        rest = &rest[i + marker.len()..];
        let start = rest.find("```json").expect("json block after marker") + "```json".len();
        let end = rest[start..].find("```").expect("closing fence") + start;
        out.push(rest[start..end].trim().to_string());
        rest = &rest[end..];
    }
    out
}

/// Permission requests in the Tree example (no standalone example exists).
fn tree_permissions(doc: &str) -> Vec<String> {
    examples(doc, "Tree")
        .iter()
        .flat_map(|t| {
            let v: serde_json::Value = serde_json::from_str(t).expect("tree example is JSON");
            v["permissions"].as_array().cloned().unwrap_or_default()
        })
        .map(|p| p.to_string())
        .collect()
}

#[test]
fn journal_examples_deserialize() {
    let doc = protocol_doc();
    let ex = examples(&doc, "JournalEvent");
    assert!(ex.len() >= 2, "expected the JournalEvent examples, found {}", ex.len());
    let events: Vec<JournalEvent> =
        ex.iter().map(|s| serde_json::from_str(s).unwrap_or_else(|e| panic!("{e}: {s}"))).collect();

    let done = events.iter().find(|e| e.kind == JournalKind::SubagentDone).expect("subagent_done");
    assert_eq!(done.role, Role::Explore);
    assert_eq!(done.duration_ms, Some(11000));
    assert!(done.cost_usd.unwrap() > 0.0);
    assert_eq!(done.cost_exact, Some(true));
    let needs = events.iter().find(|e| e.kind == JournalKind::NeedsYou).expect("needs_you");
    assert_eq!(needs.tool.as_deref(), Some("Bash"));

    let needs = events.iter().find(|e| e.kind == JournalKind::NeedsYou).expect("needs_you");
    assert_eq!(needs.reason.as_deref(), Some("permission"));
    assert!(needs.request_id.is_some());

    // Round trip keeps every field.
    for (src, ev) in ex.iter().zip(&events) {
        let a: serde_json::Value = serde_json::from_str(src).unwrap();
        let b = serde_json::to_value(ev).unwrap();
        assert_eq!(a, b);
    }
}

#[test]
fn decision_example_deserializes() {
    let doc = protocol_doc();
    let ex = examples(&doc, "Decision");
    assert!(!ex.is_empty());
    for s in &ex {
        let d: Decision = serde_json::from_str(s).unwrap();
        assert_eq!(d.decision, DecisionKind::Deny);
        assert_eq!(d.by, Some(DecisionBy::Voice));
        let back: serde_json::Value = serde_json::to_value(&d).unwrap();
        assert_eq!(back, serde_json::from_str::<serde_json::Value>(s).unwrap());
    }
}

#[test]
fn permission_requests_in_tree_deserialize() {
    let doc = protocol_doc();
    let perms = tree_permissions(&doc);
    assert!(!perms.is_empty());
    for s in &perms {
        let p: PermissionRequest = serde_json::from_str(s).unwrap_or_else(|e| panic!("{e}: {s}"));
        assert_eq!(p.state, PermissionState::Open);
    }
}

/// What the daemon sends may grow within 1.x (docs/desk-protocol.md,
/// "Versioni"): unknown fields are ignored. What the deck sends stays strict.
#[test]
fn unknown_daemon_fields_are_ignored() {
    let doc = protocol_doc();
    let ex = &examples(&doc, "JournalEvent")[0];
    let mut v: serde_json::Value = serde_json::from_str(ex).unwrap();
    v["surprise"] = serde_json::json!(1);
    assert!(serde_json::from_value::<JournalEvent>(v).is_ok());

    let mut p: serde_json::Value = serde_json::from_str(&tree_permissions(&doc)[0]).unwrap();
    p["extra"] = serde_json::json!("x");
    assert!(serde_json::from_value::<PermissionRequest>(p).is_ok());

    let mut d = serde_json::json!({"decision": "allow"});
    d["extra"] = serde_json::json!(true);
    assert!(serde_json::from_value::<Decision>(d).is_err());
}

#[test]
fn unknown_enum_values_are_rejected() {
    let doc = protocol_doc();
    let mut v: serde_json::Value = serde_json::from_str(&examples(&doc, "JournalEvent")[0]).unwrap();
    v["kind"] = serde_json::json!("subagent_exploded");
    assert!(serde_json::from_value::<JournalEvent>(v).is_err());
}

#[test]
fn voice_decisions_serialize_like_the_contract() {
    assert_eq!(serde_json::to_string(&Decision::voice_allow()).unwrap(), r#"{"decision":"allow","by":"voice"}"#);
    assert_eq!(
        serde_json::to_string(&Decision::voice_deny(Some("non adesso".into()))).unwrap(),
        r#"{"decision":"deny","message":"non adesso","by":"voice"}"#
    );
    assert_eq!(
        serde_json::to_string(&Decision::voice_deny(Some("  ".into()))).unwrap(),
        r#"{"decision":"deny","by":"voice"}"#
    );
}

#[test]
fn answer_example_deserializes() {
    let doc = protocol_doc();
    let ex = examples(&doc, "Answer");
    assert!(!ex.is_empty(), "no Answer example in the protocol doc");
    for e in ex {
        let a: Answer = serde_json::from_str(&e).unwrap_or_else(|err| panic!("{err}: {e}"));
        assert_eq!(a.source, AnswerSource::Hook);
        assert!(a.is_final());
        assert!(!a.plain.contains('#'));
    }
    let mut v: serde_json::Value = serde_json::from_str(&examples(&doc, "Answer")[0]).unwrap();
    v["surprise"] = serde_json::json!(1);
    assert!(serde_json::from_value::<Answer>(v).is_err());
}
