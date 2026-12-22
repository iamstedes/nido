//! macOS focus: the first candidate process that is an app
//! (`NSRunningApplication`; a shell or `node` under a terminal is not) is
//! activated with all its windows. For a terminal this is the terminal app,
//! for Claude or Codex the desktop app, not one conversation in it.
//! `NSRunningApplication` may be used from any thread. Not verified on a
//! Mac yet.

use objc2_app_kit::{NSApplicationActivationOptions, NSApplicationActivationPolicy, NSRunningApplication};

use super::FocusOutcome;

pub fn focus(candidates: &[(u32, String)]) -> Result<FocusOutcome, String> {
    for (pid, name) in candidates {
        let Ok(pid_t) = i32::try_from(*pid) else { continue };
        let Some(app) = NSRunningApplication::runningApplicationWithProcessIdentifier(pid_t) else {
            continue;
        };
        if app.isTerminated() || app.activationPolicy() != NSApplicationActivationPolicy::Regular {
            continue;
        }
        let shown = app
            .localizedName()
            .map(|n| n.to_string())
            .unwrap_or_else(|| name.clone());
        return if app.activateWithOptions(NSApplicationActivationOptions::ActivateAllWindows) {
            Ok(FocusOutcome::Focused { pid: *pid, name: shown })
        } else {
            Err(format!("macOS did not activate {shown} ({pid})"))
        };
    }
    Ok(FocusOutcome::NoWindow)
}
