//! Client of the Nidō daemon: the `/desk/v1` API of
//! `docs/desk-protocol.md`, over the daemon's unix socket (Windows 10 1803+
//! included) or, for development, its loopback HTTP listener.
//!
//! - [`Endpoint`]: where the daemon listens, and how to open a connection;
//! - [`DeskClient`]: one-shot requests (tree, decisions, focus target, text);
//! - [`events::run`]: the SSE stream, with reconnection (backoff 1→10 s),
//!   the 40 s watchdog and `Last-Event-ID`;
//! - [`sse::Parser`]: the `text/event-stream` parser.
//!
//! The payloads stay `serde_json::Value`: their shape is the contract's
//! (`desktop/contract/desk-api.ts`), and the app forwards them to the UI as
//! they are. Only what the Rust side itself reads is typed ([`FocusTarget`],
//! [`TreeSummary`]).

pub mod backoff;
mod client;
mod endpoint;
pub mod events;
pub mod sse;
mod types;

pub use client::{DeskClient, Error, Response};
pub use endpoint::Endpoint;
pub use types::{FocusTarget, Process, TreeSummary};
