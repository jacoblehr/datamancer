mod commands;
mod sidecar;

use tauri::Manager;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        .setup(|app| {
            let handle = app.handle().clone();
            sidecar::start(handle)?;
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![commands::invoke_backend])
        .run(tauri::generate_context!())
        .expect("error while running Refinery");
}
