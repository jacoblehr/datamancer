use tauri::{AppHandle, Manager};
use tauri_plugin_shell::ShellExt;

/// Shared state holding the Go backend's HTTP port.
pub struct BackendPort(pub u16);

/// Starts the Go backend sidecar and waits for it to report its port via stdout.
pub fn start(app: AppHandle) -> Result<(), Box<dyn std::error::Error>> {
    let sidecar_cmd = app
        .shell()
        .sidecar("refinery-backend")
        .map_err(|e| format!("sidecar not found: {e}"))?;

    let (mut rx, _child) = sidecar_cmd
        .spawn()
        .map_err(|e| format!("sidecar spawn failed: {e}"))?;

    // Block until the backend writes "PORT=<n>" to stdout.
    let port = wait_for_port(&mut rx)?;

    app.manage(BackendPort(port));
    Ok(())
}

fn wait_for_port(
    rx: &mut tauri::async_runtime::Receiver<tauri_plugin_shell::process::CommandEvent>,
) -> Result<u16, String> {
    use tauri_plugin_shell::process::CommandEvent;

    // Poll with a hard timeout of 10 seconds.
    let deadline = std::time::Instant::now() + std::time::Duration::from_secs(10);

    loop {
        if std::time::Instant::now() > deadline {
            return Err("timed out waiting for backend to start".to_string());
        }

        match rx.try_recv() {
            Ok(CommandEvent::Stdout(line)) => {
                let text = String::from_utf8_lossy(&line);
                if let Some(port_str) = text.trim().strip_prefix("PORT=") {
                    match port_str.parse::<u16>() {
                        Ok(p) => return Ok(p),
                        Err(e) => return Err(format!("invalid port from backend: {e}")),
                    }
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
