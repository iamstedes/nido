//! The connection to the daemon: the event stream (desk_client::events)
//! forwarded to the webview as Tauri events, the last tree and status kept
//! for late listeners (`desk_snapshot`), and the tray kept in step.

use std::sync::Mutex;

use desk_client::events::{self, ConnState, Status, Update};
use desk_client::{DeskClient, Endpoint, TreeSummary};
use serde_json::Value;
use tauri::async_runtime::JoinHandle;
use tauri::{AppHandle, Emitter, Manager};

use crate::{events as ev, tray, AppState};

pub struct Connection {
    inner: Mutex<Inner>,
}

struct Inner {
    client: Option<DeskClient>,
    task: Option<JoinHandle<()>>,
    tree: Option<Value>,
    status: Status,
    waiting: usize,
}

impl Default for Connection {
    fn default() -> Self {
        Connection {
            inner: Mutex::new(Inner {
                client: None,
                task: None,
                tree: None,
                status: Status {
                    state: ConnState::Connecting,
                    endpoint: String::new(),
                    retry_in_ms: None,
                    error: None,
                },
                waiting: 0,
            }),
        }
    }
}

impl Connection {
    /// (Re)connects to the endpoint, dropping the current stream.
    pub fn start(&self, app: &AppHandle, endpoint: Endpoint) {
        let client = DeskClient::new(endpoint);
        let mut inner = self.inner.lock().unwrap();
        if let Some(t) = inner.task.take() {
            t.abort();
        }
        inner.tree = None;
        inner.client = Some(client.clone());
        let app2 = app.clone();
        inner.task = Some(tauri::async_runtime::spawn(events::run(
            client,
            events::Config::default(),
            None,
            move |u| on_update(&app2, u),
        )));
    }

    /// Nodes that need you, as the tray shows them.
    pub fn waiting(&self) -> usize {
        self.inner.lock().unwrap().waiting
    }

    pub fn client(&self) -> Option<DeskClient> {
        self.inner.lock().unwrap().client.clone()
    }

    pub fn snapshot(&self) -> (Option<Value>, Status) {
        let inner = self.inner.lock().unwrap();
        (inner.tree.clone(), inner.status.clone())
    }

    /// Records a tree; returns the new number of nodes that need you when it changed.
    fn set_tree(&self, tree: &Value) -> Option<usize> {
        let mut inner = self.inner.lock().unwrap();
        inner.tree = Some(tree.clone());
        let n = TreeSummary::of(tree).waiting;
        (n != inner.waiting).then(|| {
            inner.waiting = n;
            n
        })
    }

    fn set_status(&self, s: &Status) {
        self.inner.lock().unwrap().status = s.clone();
    }
}

fn on_update(app: &AppHandle, u: Update) {
    let state = app.state::<AppState>();
    if let Some(v) = app.try_state::<std::sync::Arc<crate::voice::Voice>>() {
        match &u {
            Update::Tree(t) => v.on_tree(t),
            Update::Journal(j) => v.on_journal(j),
            Update::Permission(p) => v.on_permission(p),
            Update::Status(_) => {}
        }
    }
    let res = match &u {
        Update::Tree(t) => {
            if let Some(n) = state.conn.set_tree(t) {
                tray::set_waiting(app, n);
            }
            app.emit(ev::TREE, t)
        }
        Update::Journal(j) => app.emit(ev::JOURNAL, j),
        Update::Permission(p) => app.emit(ev::PERMISSION, p),
        Update::Status(s) => {
            state.conn.set_status(s);
            app.emit(ev::CONNECTION, s)
        }
    };
    if let Err(e) = res {
        log::warn!("emit: {e}");
    }
}
