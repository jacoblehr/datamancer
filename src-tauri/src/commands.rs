use serde_json::Value;
use tauri::State;

use crate::sidecar::BackendPort;

/// Return the port on which the Go backend is listening.
/// Used by the frontend to open a direct WebSocket connection.
#[tauri::command]
pub async fn get_backend_port(port: State<'_, BackendPort>) -> Result<u16, String> {
    Ok(port.0)
}

///
/// Called from the frontend via `invoke("invoke_backend", { method, path, body })`.
/// Returns the raw JSON response from the backend.
#[tauri::command]
pub async fn invoke_backend(
    method: String,
    path: String,
    body: Option<Value>,
    port: State<'_, BackendPort>,
) -> Result<Value, String> {
    validate_backend_path(&path)?;

    let base = format!("http://127.0.0.1:{}", port.0);
    let url = format!("{}{}", base, path);

    let client = reqwest::Client::new();
    let req = match method.to_uppercase().as_str() {
        "GET" => client.get(&url),
        "POST" => {
            let b = client.post(&url);
            if let Some(json) = body {
                b.json(&json)
            } else {
                b
            }
        }
        "PUT" => {
            let b = client.put(&url);
            if let Some(json) = body {
                b.json(&json)
            } else {
                b
            }
        }
        "PATCH" => {
            let b = client.patch(&url);
            if let Some(json) = body {
                b.json(&json)
            } else {
                b
            }
        }
        "DELETE" => {
            let b = client.delete(&url);
            if let Some(json) = body {
                b.json(&json)
            } else {
                b
            }
        }
        other => return Err(format!("unsupported method: {other}")),
    };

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
