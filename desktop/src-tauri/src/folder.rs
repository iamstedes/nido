//! The system's own folder window, for the project folder of a new session
//! (src/components/NewSession.svelte). The page can only call this command:
//! capabilities/default.json gives it none of the dialog plugin's own.

use std::path::{Path, PathBuf};
use std::time::Duration;

use tauri::{AppHandle, WebviewWindow};
use tauri_plugin_dialog::DialogExt;

use crate::commands::{CmdError, Result};
use crate::{i18n, window};

/// Asks for a folder, starting from `from` when it exists. None: the person cancelled.
/// It opens nothing else and remembers nothing.
#[tauri::command]
pub async fn choose_folder(app: AppHandle, from: String) -> Result<Option<String>> {
    let deck = window::deck(&app).ok_or_else(|| CmdError::local("Nidō's window is gone"))?;
    // The deck stays above other windows: only a window that belongs to it is above it too.
    let mut dialog = app
        .dialog()
        .file()
        .set_parent(&deck)
        .set_title(i18n::t("newSession.chooseTitle", &[]));
    if let Some(dir) = start_folder(&from) {
        dialog = dialog.set_directory(dir);
    }
    let (tx, rx) = tokio::sync::oneshot::channel();
    dialog.pick_folder(move |chosen| {
        let _ = tx.send(chosen);
    });
    let chosen = rx.await;
    take_focus_back(&app, &deck).await;
    let Some(chosen) = chosen.map_err(|_| CmdError::local("the system did not open it"))? else {
        return Ok(None);
    };
    let path = chosen.into_path().map_err(|e| CmdError::local(e.to_string()))?;
    unchanged(path).map(Some)
}

/// The keyboard goes back to the deck, which not every system does by itself. The window manager
/// may still be closing the folder window: ask again, for a moment.
async fn take_focus_back(app: &AppHandle, deck: &WebviewWindow) {
    for _ in 0..10 {
        if deck.is_focused().unwrap_or(false) {
            return;
        }
        window::show_focused(app);
        #[cfg(target_os = "linux")]
        focus_now(deck);
        tokio::time::sleep(Duration::from_millis(50)).await;
    }
}

/// X11: `set_focus` carries the time of the last key or click in Nidō, older than the moment the
/// window manager gave the focus to another app, so it is refused. This asks without a time.
#[cfg(target_os = "linux")]
fn focus_now(deck: &WebviewWindow) {
    let win = deck.clone();
    let _ = deck.run_on_main_thread(move || {
        use gtk::prelude::WidgetExt;
        if let Some(gdk) = win.gtk_window().ok().and_then(|w| w.window()) {
            gdk.focus(gtk::gdk::ffi::GDK_CURRENT_TIME as u32);
        }
    });
}

/// Rebuilt from its parts: on Windows the folder window does not take the `/` a person may type.
fn start_folder(typed: &str) -> Option<PathBuf> {
    let path = Path::new(typed);
    (path.is_absolute() && path.is_dir()).then(|| path.components().collect())
}

/// The path as text, or an error: never one with replaced characters, which names another folder.
fn unchanged(path: PathBuf) -> Result<String> {
    path.into_os_string()
        .into_string()
        .map_err(|_| CmdError::local("the folder's name is not valid Unicode"))
}

#[cfg(test)]
mod tests {
    use super::{start_folder, unchanged};

    #[test]
    fn it_starts_only_from_an_absolute_folder_that_exists() {
        let dir = tempfile::tempdir().unwrap();
        let project = dir.path().join("perché no");
        std::fs::create_dir(&project).unwrap();
        assert_eq!(start_folder(project.to_str().unwrap()), Some(project.clone()));
        let file = project.join("a.txt");
        std::fs::write(&file, "").unwrap();
        for bad in [file.to_str().unwrap(), dir.path().join("gone").to_str().unwrap(), "", "src", "~"] {
            assert_eq!(start_folder(bad), None, "{bad}");
        }
    }

    #[cfg(windows)]
    #[test]
    fn a_typed_slash_becomes_the_one_windows_uses() {
        assert_eq!(start_folder("C:/Windows").unwrap().to_str(), Some(r"C:\Windows"));
        assert_eq!(start_folder(r"C:\").unwrap().to_str(), Some(r"C:\"));
    }

    #[test]
    fn the_path_arrives_as_the_system_gave_it() {
        for p in ["/home/user/My project ", "/home/user/perché/日本", r"C:\", r"\\server\share\My project"] {
            assert_eq!(unchanged(p.into()).unwrap(), p);
        }
    }

    #[cfg(target_os = "linux")]
    #[test]
    fn a_name_that_is_not_text_is_an_error_not_another_folder() {
        use std::os::unix::ffi::OsStringExt;
        assert!(unchanged(std::ffi::OsString::from_vec(b"/tmp/caf\xe9".to_vec()).into()).is_err());
    }
}
