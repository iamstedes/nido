//! The daemon as a sidecar (decision D4): `agentctl` shipped next to the
//! app (tauri.conf.json externalBin), started with it, checked every 5 s,
//! restarted with backoff when it exits or stops answering, stopped when the
//! app quits.

use std::sync::{Arc, Mutex};
use std::time::Duration;

use desk_client::backoff::Backoff;
use desk_client::DeskClient;
use serde::Serialize;
use tauri::async_runtime::JoinHandle;
use tauri::{AppHandle, Emitter};
use tauri_plugin_shell::process::{CommandChild, CommandEvent};
use tauri_plugin_shell::ShellExt;

use crate::events as ev;

const HEALTH_EVERY: Duration = Duration::from_secs(5);
/// Failed health checks in a row before the sidecar is restarted.
const HEALTH_FAILS: u32 = 3;
/// A sidecar that ran this long resets the backoff.
const STABLE_AFTER: Duration = Duration::from_secs(60);

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum SidecarState {
    Running,
    Stopped,
    Restarting,
    External,
    /// A daemon already answered on the endpoint (one left by an earlier run,
    /// or started by hand): the app uses it and starts its own only if it goes.
    Adopted,
}

/// `SidecarStatus` in transport.ts.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SidecarStatus {
    pub state: SidecarState,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pid: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restart_in_ms: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}

impl SidecarStatus {
    fn of(state: SidecarState) -> Self {
        SidecarStatus {
            state,
            pid: None,
            restart_in_ms: None,
            error: None,
        }
    }
}

#[derive(Clone)]
pub struct Sidecar {
    inner: Arc<Mutex<Inner>>,
}

struct Inner {
    child: Option<CommandChild>,
    task: Option<JoinHandle<()>>,
    status: SidecarStatus,
}

impl Default for Sidecar {
    fn default() -> Self {
        Sidecar {
            inner: Arc::new(Mutex::new(Inner {
                child: None,
                task: None,
                status: SidecarStatus::of(SidecarState::Stopped),
            })),
        }
    }
}

impl Sidecar {
    /// Starts (or restarts) the supervisor. `args` None: the daemon is external.
    pub fn start(&self, app: &AppHandle, args: Option<Vec<String>>, health: DeskClient) {
        self.stop();
        let Some(args) = args else {
            self.set(app, SidecarStatus::of(SidecarState::External));
            return;
        };
        let me = self.clone();
        let app2 = app.clone();
        let task =
            tauri::async_runtime::spawn(async move { me.supervise(app2, args, health).await });
        self.inner.lock().unwrap().task = Some(task);
    }

    /// Stops the supervisor and kills the daemon.
    pub fn stop(&self) {
        let mut inner = self.inner.lock().unwrap();
        if let Some(t) = inner.task.take() {
            t.abort();
        }
        if let Some(c) = inner.child.take() {
            log::info!("sidecar: stopping pid {}", c.pid());
            let _ = c.kill();
        }
        inner.status = SidecarStatus::of(SidecarState::Stopped);
    }

    pub fn status(&self) -> SidecarStatus {
        self.inner.lock().unwrap().status.clone()
    }

    fn set(&self, app: &AppHandle, s: SidecarStatus) {
        self.inner.lock().unwrap().status = s.clone();
        let _ = app.emit(ev::SIDECAR, s);
    }

    fn kill_child(&self) {
        if let Some(c) = self.inner.lock().unwrap().child.take() {
            let _ = c.kill();
        }
    }

    async fn supervise(&self, app: AppHandle, args: Vec<String>, health: DeskClient) {
        let mut backoff = Backoff::new(Duration::from_secs(1), Duration::from_secs(30));
        loop {
            // Don't start a second daemon over one that already answers: the
            // mock would remove its socket and then fail on the busy port.
            if health.tree().await.is_ok() {
                log::info!(
                    "sidecar: a daemon already answers at {}; using it",
                    health.endpoint
                );
                self.set(&app, SidecarStatus::of(SidecarState::Adopted));
                while health.tree().await.is_ok() {
                    tokio::time::sleep(HEALTH_EVERY).await;
                }
                log::warn!("sidecar: the adopted daemon stopped answering; starting ours");
            }
            let error = match app
                .shell()
                .sidecar("agentctl")
                .map(|c| c.env("NIDO_LANG", crate::i18n::current()).args(&args).spawn())
            {
                Err(e) | Ok(Err(e)) => format!("cannot start agentctl: {e}"),
                Ok(Ok((rx, child))) => {
                    let pid = child.pid();
                    log::info!("sidecar: agentctl {} (pid {pid})", args.join(" "));
                    self.inner.lock().unwrap().child = Some(child);
                    self.set(
                        &app,
                        SidecarStatus {
                            pid: Some(pid),
                            ..SidecarStatus::of(SidecarState::Running)
                        },
                    );
                    let started = tokio::time::Instant::now();
                    let err = self.watch(rx, &health).await;
                    self.kill_child();
                    if started.elapsed() >= STABLE_AFTER {
                        backoff.reset();
                    }
                    err
                }
            };
            let delay = backoff.next_delay();
            log::warn!("sidecar: {error}; restarting in {delay:?}");
            self.set(
                &app,
                SidecarStatus {
                    restart_in_ms: Some(delay.as_millis() as u64),
                    error: Some(error),
                    ..SidecarStatus::of(SidecarState::Restarting)
                },
            );
            tokio::time::sleep(delay).await;
        }
    }

    /// Until the daemon exits or fails HEALTH_FAILS checks in a row; returns why.
    async fn watch(
        &self,
        mut rx: tauri::async_runtime::Receiver<CommandEvent>,
        health: &DeskClient,
    ) -> String {
        let mut tick =
            tokio::time::interval_at(tokio::time::Instant::now() + HEALTH_EVERY, HEALTH_EVERY);
        let mut fails = 0;
        let mut last_err = String::new();
        loop {
            tokio::select! {
                e = rx.recv() => match e {
                    Some(CommandEvent::Stdout(line)) => log::info!("agentctl: {}", String::from_utf8_lossy(&line).trim_end()),
                    Some(CommandEvent::Stderr(line)) => {
                        last_err = String::from_utf8_lossy(&line).trim_end().to_string();
                        log::warn!("agentctl: {last_err}");
                    }
                    Some(CommandEvent::Error(e)) => last_err = e,
                    Some(CommandEvent::Terminated(p)) => {
                        return format!("agentctl exited (code {:?}){}", p.code, if last_err.is_empty() { String::new() } else { format!(": {last_err}") });
                    }
                    Some(_) => {}
                    None => return "agentctl output closed".into(),
                },
                _ = tick.tick() => match health.tree().await {
                    Ok(_) => fails = 0,
                    Err(e) => {
                        fails += 1;
                        log::warn!("sidecar health check {fails}/{HEALTH_FAILS}: {e}");
                        if fails >= HEALTH_FAILS {
                            return format!("agentctl not answering: {e}");
                        }
                    }
                },
            }
        }
    }
}
