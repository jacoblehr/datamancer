use std::sync::Mutex;
use std::time::{Duration, Instant};

use serde::Serialize;
use tauri::{AppHandle, Emitter, Manager};
use tauri_plugin_shell::process::{CommandChild, CommandEvent};
use tauri_plugin_shell::ShellExt;
use tokio::sync::mpsc::error::TryRecvError;

/// How to reach the Go backend: its loopback port and the per-launch token it
/// requires on every request (Bearer header, or WebSocket subprotocol).
#[derive(Clone, Serialize)]
pub struct BackendConnection {
    pub port: u16,
    pub token: String,
}

/// The running backend's connection, replaced when the backend restarts.
/// `None` while it is down or restarting.
#[derive(Default)]
pub struct Backend(Mutex<Option<BackendConnection>>);

impl Backend {
    pub fn current(&self) -> Result<BackendConnection, String> {
        self.0
            .lock()
            .map_err(|_| "backend state poisoned".to_string())?
            .clone()
            .ok_or_else(|| "the backend is restarting; try again in a moment".to_string())
    }

    fn set_connection(&self, connection: Option<BackendConnection>) {
        if let Ok(mut current) = self.0.lock() {
            *current = connection;
        }
    }
}

/// Restart policy after an unexpected backend exit.
const MAX_RESTARTS: u32 = 3;
const RESTART_WINDOW: Duration = Duration::from_secs(300);

/// Starts the Go backend sidecar, waits for its handshake, and supervises it:
/// if the backend exits, the frontend is told ("backend://exited") and the
/// backend is restarted with backoff, at most MAX_RESTARTS times per
/// RESTART_WINDOW ("backend://restarted" or "backend://failed").
///
/// The backend shuts itself down gracefully when its stdin closes, which
/// happens when this process exits, so it is never orphaned.
pub fn start(app: AppHandle) -> Result<(), Box<dyn std::error::Error>> {
    let (connection, rx, child) = spawn(&app)?;
    app.manage(Backend(Mutex::new(Some(connection))));
    supervise(app, rx, child);
    Ok(())
}

type Events = tauri::async_runtime::Receiver<CommandEvent>;

fn spawn(app: &AppHandle) -> Result<(BackendConnection, Events, CommandChild), String> {
    let (mut rx, child) = app
        .shell()
        .sidecar("datamancer-backend")
        .map_err(|e| format!("sidecar not found: {e}"))?
        .args(["serve"])
        .spawn()
        .map_err(|e| format!("sidecar spawn failed: {e}"))?;
    match wait_for_connection(&mut rx) {
        Ok(connection) => Ok((connection, rx, child)),
        Err(error) => {
            let _ = child.kill();
            Err(error)
        }
    }
}

fn supervise(app: AppHandle, mut rx: Events, child: CommandChild) {
    tauri::async_runtime::spawn(async move {
        // Owning the child keeps its stdin pipe open for the app's lifetime.
        let mut child = child;
        let mut restarts: Vec<Instant> = Vec::new();
        loop {
            let exit = loop {
                match rx.recv().await {
                    Some(CommandEvent::Stderr(line)) => {
                        eprintln!("[backend] {}", String::from_utf8_lossy(&line));
                    }
                    Some(CommandEvent::Terminated(payload)) => break format!("{:?}", payload.code),
                    Some(CommandEvent::Error(e)) => break e,
                    Some(_) => {}
                    None => break "event stream closed".to_string(),
                }
            };
            // An event-stream error doesn't guarantee a process exit. Close
            // the old stdin before trying to start another data-directory writer.
            drop(child);
            eprintln!("[backend] exited: {exit}");
            app.state::<Backend>().set_connection(None);
            let _ = app.emit("backend://exited", exit.clone());

            let now = Instant::now();
            restarts.retain(|t| now.duration_since(*t) < RESTART_WINDOW);
            if restarts.len() as u32 >= MAX_RESTARTS {
                let _ = app.emit(
                    "backend://failed",
                    format!("the backend stopped {MAX_RESTARTS} times in a row ({exit}); restart Datamancer"),
                );
                return;
            }
            restarts.push(now);
            tokio::time::sleep(Duration::from_secs(1u64 << restarts.len())).await;
            let handle = app.clone();
            let restarted = tauri::async_runtime::spawn_blocking(move || spawn(&handle))
                .await
                .map_err(|e| e.to_string())
                .and_then(|result| result);
            match restarted {
                Ok((connection, next_rx, next_child)) => {
                    app.state::<Backend>().set_connection(Some(connection));
                    rx = next_rx;
                    child = next_child;
                    let _ = app.emit("backend://restarted", ());
                }
                Err(e) => {
                    let _ = app.emit(
                        "backend://failed",
                        format!("could not restart the backend: {e}"),
                    );
                    return;
                }
            }
        }
    });
}

/// Accumulates the startup handshake. The backend prints `TOKEN=<hex>` and
/// then `PORT=<n>`; PORT means ready, so a token must already be known.
#[derive(Default)]
struct Handshake {
    token: Option<String>,
}

impl Handshake {
    /// Feeds one stdout chunk. Returns the connection once PORT arrives.
    fn feed(&mut self, chunk: &str) -> Result<Option<BackendConnection>, String> {
        for line in chunk.lines().map(str::trim) {
            if let Some(token) = line.strip_prefix("TOKEN=") {
                if token.is_empty() || !token.chars().all(|c| c.is_ascii_hexdigit()) {
                    return Err("invalid token from backend".to_string());
                }
                self.token = Some(token.to_string());
            } else if let Some(port_str) = line.strip_prefix("PORT=") {
                let port = port_str
                    .parse::<u16>()
                    .map_err(|e| format!("invalid port from backend: {e}"))?;
                let token = self
                    .token
                    .take()
                    .ok_or("backend reported a port before its auth token")?;
                return Ok(Some(BackendConnection { port, token }));
            }
        }
        Ok(None)
    }
}

fn wait_for_connection(rx: &mut Events) -> Result<BackendConnection, String> {
    // Poll with a hard timeout of 10 seconds.
    let deadline = Instant::now() + Duration::from_secs(10);
    let mut handshake = Handshake::default();
    let mut writer_conflict = None;

    loop {
        if Instant::now() > deadline {
            return Err("timed out waiting for backend to start".to_string());
        }

        match rx.try_recv() {
            Ok(CommandEvent::Stdout(line)) => {
                if let Some(connection) = handshake.feed(&String::from_utf8_lossy(&line))? {
                    return Ok(connection);
                }
            }
            Ok(CommandEvent::Stderr(line)) => {
                let line = String::from_utf8_lossy(&line);
                eprintln!("[backend] {line}");
                if let Some((_, advice)) = line.split_once("data directory is already in use: ") {
                    writer_conflict = Some(format!(
                        "Data directory is already in use: {}",
                        advice.trim()
                    ));
                }
            }
            Ok(CommandEvent::Error(e)) => {
                return Err(format!("sidecar error: {e}"));
            }
            Ok(CommandEvent::Terminated(status)) => {
                return Err(writer_conflict
                    .unwrap_or_else(|| format!("backend exited early: {:?}", status)));
            }
            Ok(_) => {}
            Err(TryRecvError::Disconnected) => {
                return Err(writer_conflict
                    .unwrap_or_else(|| "backend event stream closed before startup".to_string()));
            }
            Err(TryRecvError::Empty) => std::thread::sleep(Duration::from_millis(50)),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::{wait_for_connection, Handshake};

    #[test]
    fn startup_reports_closed_event_stream() {
        let (tx, mut rx) = tokio::sync::mpsc::channel(1);
        drop(tx);
        assert!(matches!(wait_for_connection(&mut rx), Err(error)
            if error == "backend event stream closed before startup"));
    }

    #[test]
    fn handshake_reads_token_then_port_across_chunks() {
        let mut h = Handshake::default();
        assert!(h.feed("TOKEN=abc123\n").unwrap().is_none());
        let c = h.feed("PORT=4242\n").unwrap().expect("connection");
        assert_eq!((c.port, c.token.as_str()), (4242, "abc123"));
    }

    #[test]
    fn handshake_reads_both_lines_in_one_chunk() {
        let c = Handshake::default()
            .feed("TOKEN=ff00\nPORT=1\n")
            .unwrap()
            .expect("connection");
        assert_eq!((c.port, c.token.as_str()), (1, "ff00"));
    }

    #[test]
    fn handshake_rejects_port_without_token_and_bad_tokens() {
        assert!(Handshake::default().feed("PORT=4242\n").is_err());
        assert!(Handshake::default().feed("TOKEN=\n").is_err());
        assert!(Handshake::default().feed("TOKEN=not hex!\n").is_err());
    }
}
