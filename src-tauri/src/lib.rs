mod commands;
mod sidecar;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            let handle = app.handle().clone();
            sidecar::start(handle)?;
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::invoke_backend,
            commands::get_backend_connection,
            commands::open_recipe_file,
        ])
        .run(tauri::generate_context!())
        .expect("error while running Datamancer");
}
