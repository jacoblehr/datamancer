use std::{sync::OnceLock, time::Duration};

use reqwest::Method;
use serde::Serialize;
use serde_json::Value;
use tauri::State;

use crate::sidecar::{Backend, BackendConnection};

/// A failed backend call as the frontend receives it. `status` is the HTTP
/// status, or 0 when the request never got a response (backend restarting,
/// connection refused, invalid request).
#[derive(Debug, Serialize, PartialEq)]
pub struct BackendError {
    pub status: u16,
    pub message: String,
}

impl BackendError {
    fn local(message: impl Into<String>) -> Self {
        Self {
            status: 0,
            message: message.into(),
        }
    }
}

/// One HTTP client for every call, so connections to the backend are reused.
fn client() -> &'static reqwest::Client {
    static CLIENT: OnceLock<reqwest::Client> = OnceLock::new();
    CLIENT.get_or_init(reqwest::Client::new)
}

/// Return the backend port and auth token. Used by the frontend to open a
/// direct WebSocket connection, which cannot go through `invoke_backend`.
/// The token is presented as a WebSocket subprotocol because browsers cannot
/// set headers on WebSocket handshakes.
#[tauri::command]
pub async fn get_backend_connection(
    backend: State<'_, Backend>,
) -> Result<BackendConnection, String> {
    backend.current()
}

/// Proxies a request to the Go backend, adding the launch token.
///
/// Called from the frontend via `invoke("invoke_backend", { method, path, body })`.
/// Returns the backend's JSON response, or a [`BackendError`] with the HTTP
/// status and the backend's message.
#[tauri::command]
pub async fn invoke_backend(
    method: String,
    path: String,
    body: Option<Value>,
    timeout_ms: Option<u64>,
    backend: State<'_, Backend>,
) -> Result<Value, BackendError> {
    validate_backend_path(&path).map_err(BackendError::local)?;
    let backend = backend.current().map_err(BackendError::local)?;

    let url = format!("http://127.0.0.1:{}{}", backend.port, path);
    let method = match method.to_uppercase().as_str() {
        "GET" => Method::GET,
        "POST" => Method::POST,
        "PUT" => Method::PUT,
        "PATCH" => Method::PATCH,
        "DELETE" => Method::DELETE,
        other => return Err(BackendError::local(format!("unsupported method: {other}"))),
    };

    let mut req = client()
        .request(method.clone(), &url)
        .bearer_auth(&backend.token);
    if let Some(ms) = timeout_ms {
        if !(1..=120_000).contains(&ms) {
            return Err(BackendError::local("invalid backend request timeout"));
        }
        // Bound the actual HTTP request, including the body, not just the UI's wait.
        req = req.timeout(Duration::from_millis(ms));
    }
    if method != Method::GET {
        if let Some(json) = body {
            req = req.json(&json);
        }
    }

    let resp = req
        .send()
        .await
        .map_err(|e| BackendError::local(format!("backend request failed: {e}")))?;
    let status = resp.status().as_u16();
    // No-content responses have no body to parse.
    if status == 204 {
        return Ok(Value::Null);
    }
    let text = resp.text().await.map_err(|e| BackendError {
        status,
        message: format!("could not read the backend response: {e}"),
    })?;
    response_value(status, &text)
}

/// Interprets a backend response body. Error bodies are `{"error": "..."}`;
/// anything else (a proxy page, a panic trace) is reported as text rather
/// than as a JSON parse failure.
fn response_value(status: u16, text: &str) -> Result<Value, BackendError> {
    let json = serde_json::from_str::<Value>(text);
    if (200..300).contains(&status) {
        return json.map_err(|e| BackendError {
            status,
            message: format!("the backend sent an unreadable response: {e}"),
        });
    }
    let message = json
        .ok()
        .and_then(|v| v.get("error").and_then(Value::as_str).map(str::to_owned))
        .unwrap_or_else(|| {
            let trimmed = text.trim();
            if trimmed.is_empty() {
                format!("backend error (HTTP {status})")
            } else {
                trimmed.chars().take(500).collect()
            }
        });
    Err(BackendError { status, message })
}

fn validate_backend_path(path: &str) -> Result<(), String> {
    if !path.starts_with('/') {
        return Err("backend path must be relative and start with '/'".to_string());
    }
    if path.starts_with("//") || path.contains("://") || path.contains('\\') {
        return Err("backend path must not contain an absolute URL or backslashes".to_string());
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::{response_value, validate_backend_path, BackendError};
    use serde_json::json;

    #[test]
    fn response_value_keeps_status_and_message() {
        assert_eq!(response_value(200, r#"{"a":1}"#), Ok(json!({"a": 1})));
        assert_eq!(
            response_value(409, r#"{"error":"storage is busy"}"#),
            Err(BackendError {
                status: 409,
                message: "storage is busy".into()
            })
        );
        assert_eq!(
            response_value(502, "Bad Gateway\n"),
            Err(BackendError {
                status: 502,
                message: "Bad Gateway".into()
            })
        );
        assert_eq!(
            response_value(500, ""),
            Err(BackendError {
                status: 500,
                message: "backend error (HTTP 500)".into()
            })
        );
        assert!(response_value(200, "not json")
            .unwrap_err()
            .message
            .contains("unreadable"));
    }

    #[test]
    fn backend_path_accepts_relative_api_paths() {
        assert!(validate_backend_path("/datasets/ds-1/rows?offset=0").is_ok());
    }

    #[test]
    fn backend_path_rejects_absolute_or_ambiguous_paths() {
        for path in [
            "http://127.0.0.1:1/health",
            "https://example.com",
            "//example.com/path",
            "/http://example.com",
            "/datasets\\evil",
            "datasets",
        ] {
            assert!(validate_backend_path(path).is_err(), "{path} should fail");
        }
    }
}

/// Open a workflow's recipe file in the system's default editor. Only existing
/// `*.recipe.yaml` files are opened, so the frontend cannot launch arbitrary
/// programs or documents through this command.
#[tauri::command]
pub fn open_recipe_file(path: String) -> Result<(), BackendError> {
    let file = std::path::Path::new(&path);
    if !path.ends_with(".recipe.yaml") || !file.is_file() {
        return Err(BackendError::local(
            "Only an existing recipe file can be opened",
        ));
    }
    #[cfg(target_os = "windows")]
    let mut command = {
        let mut c = std::process::Command::new("cmd");
        c.args(["/C", "start", ""]);
        c
    };
    #[cfg(target_os = "macos")]
    let mut command = std::process::Command::new("open");
    #[cfg(all(unix, not(target_os = "macos")))]
    let mut command = std::process::Command::new("xdg-open");
    command
        .arg(file)
        .spawn()
        .map(|_| ())
        .map_err(|err| BackendError::local(format!("Could not open the recipe file: {err}")))
}
