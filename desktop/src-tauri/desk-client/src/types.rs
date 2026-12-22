use serde::{Deserialize, Serialize};
use serde_json::Value;

/// `POST /desk/v1/nodes/{id}/focus-target`: where a node's window is. The
/// app does the focusing (docs/desk-protocol.md §5).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct FocusTarget {
    pub kind: String, // claude-desktop | codex-desktop | terminal | unknown
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub pid: Option<i64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub process_chain: Option<Vec<Process>>,
    #[serde(default)]
    pub cwd: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub deep_link: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct Process {
    pub pid: i64,
    pub name: String,
}

/// What the Rust side reads from a tree: how many nodes need you (the tray
/// icon) and the open requests. Everything else goes to the UI untouched.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct TreeSummary {
    pub waiting: usize,
    pub open_permissions: usize,
}

impl TreeSummary {
    pub fn of(tree: &Value) -> TreeSummary {
        let waiting = tree["sessions"]
            .as_array()
            .map(|ss| {
                ss.iter()
                    .flat_map(|s| s["nodes"].as_array().into_iter().flatten())
                    .filter(|n| n["state"] == "needs_attention")
                    .count()
            })
            .unwrap_or(0);
        let open_permissions = tree["permissions"]
            .as_array()
            .map(|ps| ps.iter().filter(|p| p["state"] == "open").count())
            .unwrap_or(0);
        TreeSummary {
            waiting,
            open_permissions,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn counts_who_waits() {
        let t = json!({
            "sessions": [
                {"nodes": [{"state": "working"}, {"state": "needs_attention"}]},
                {"nodes": [{"state": "needs_attention"}, {"state": "idle"}]}
            ],
            "permissions": [{"state": "open"}, {"state": "expired"}]
        });
        assert_eq!(
            TreeSummary::of(&t),
            TreeSummary {
                waiting: 2,
                open_permissions: 1
            }
        );
        assert_eq!(TreeSummary::of(&json!({})), TreeSummary::default());
    }

    #[test]
    fn reads_the_contract_focus_target() {
        let ft: FocusTarget = serde_json::from_value(json!({
            "kind": "terminal", "pid": 4242, "cwd": "/home/user/dev/shop-web",
            "processChain": [{"pid": 4242, "name": "node"}, {"pid": 3900, "name": "WindowsTerminal.exe"}]
        }))
        .unwrap();
        assert_eq!(ft.kind, "terminal");
        assert_eq!(ft.process_chain.unwrap()[1].name, "WindowsTerminal.exe");
    }
}
