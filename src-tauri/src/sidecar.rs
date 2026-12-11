use serde::Serialize;
use tauri::{AppHandle, Manager};
use tauri_plugin_shell::ShellExt;

/// How to reach the Go backend: its loopback port and the per-launch token it
/// requires on every request (Bearer header, or WebSocket subprotocol).
#[derive(Clone, Serialize)]
pub struct BackendConnection {
    pub port: u16,
    pub token: String,
}

/// Starts the Go backend sidecar and waits for it to report its token and port
/// on stdout, a pipe only this process reads.
pub fn start(app: AppHandle) -> Result<(), Box<dyn std::error::Error>> {
    let sidecar_cmd = app
        .shell()
        .sidecar("refinery-backend")
        .map_err(|e| format!("sidecar not found: {e}"))?;

    let (mut rx, _child) = sidecar_cmd
        .spawn()
        .map_err(|e| format!("sidecar spawn failed: {e}"))?;

    let connection = wait_for_connection(&mut rx)?;

    app.manage(connection);
    Ok(())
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

fn wait_for_connection(
    rx: &mut tauri::async_runtime::Receiver<tauri_plugin_shell::process::CommandEvent>,
) -> Result<BackendConnection, String> {
    use tauri_plugin_shell::process::CommandEvent;

    // Poll with a hard timeout of 10 seconds.
    let deadline = std::time::Instant::now() + std::time::Duration::from_secs(10);
    let mut handshake = Handshake::default();

    loop {
        if std::time::Instant::now() > deadline {
            return Err("timed out waiting for backend to start".to_string());
        }

        match rx.try_recv() {
            Ok(CommandEvent::Stdout(line)) => {
                if let Some(connection) = handshake.feed(&String::from_utf8_lossy(&line))? {
                    return Ok(connection);
                }
            }
            Ok(CommandEvent::Stderr(line)) => {
                // Log backend stderr for debugging; not fatal.
                eprintln!("[backend] {}", String::from_utf8_lossy(&line));
            }
            Ok(CommandEvent::Error(e)) => {
                return Err(format!("sidecar error: {e}"));
            }
            Ok(CommandEvent::Terminated(status)) => {
                return Err(format!("backend exited early: {:?}", status));
            }
            _ => {
                // No event yet; yield briefly.
                std::thread::sleep(std::time::Duration::from_millis(50));
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::Handshake;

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
