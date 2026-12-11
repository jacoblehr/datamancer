use reqwest::Method;
use serde_json::Value;
use tauri::State;

use crate::sidecar::{Backend, BackendConnection};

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
/// Returns the raw JSON response from the backend.
#[tauri::command]
pub async fn invoke_backend(
    method: String,
    path: String,
    body: Option<Value>,
    backend: State<'_, Backend>,
) -> Result<Value, String> {
    validate_backend_path(&path)?;
    let backend = backend.current()?;

    let url = format!("http://127.0.0.1:{}{}", backend.port, path);
    let method = match method.to_uppercase().as_str() {
        "GET" => Method::GET,
        "POST" => Method::POST,
        "PUT" => Method::PUT,
        "PATCH" => Method::PATCH,
        "DELETE" => Method::DELETE,
        other => return Err(format!("unsupported method: {other}")),
    };

    let mut req = reqwest::Client::new()
        .request(method.clone(), &url)
        .bearer_auth(&backend.token);
    if method != Method::GET {
        if let Some(json) = body {
            req = req.json(&json);
        }
    }

    let resp = req
        .send()
        .await
        .map_err(|e| format!("backend request failed: {e}"))?;

    let status = resp.status();

    // No-content responses have no body to parse.
    if status.as_u16() == 204 {
        return Ok(Value::Null);
    }

    let json: Value = resp
        .json()
        .await
        .map_err(|e| format!("failed to parse backend response: {e}"))?;

    if !status.is_success() {
        let msg = json
            .get("error")
            .and_then(|v| v.as_str())
            .unwrap_or("backend error");
        return Err(msg.to_string());
    }

    Ok(json)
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
    use super::validate_backend_path;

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
