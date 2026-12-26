use std::fs;
use std::path::PathBuf;
use std::sync::Mutex;

use objc2_app_kit::{NSWindow, NSWindowFrameAutosaveName};
use tauri::ipc::CapabilityBuilder;
use tauri::menu::{CheckMenuItem, Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::TrayIconBuilder;
use tauri::webview::NewWindowResponse;
use tauri::{
    AppHandle, Env, Manager, RunEvent, Url, WebviewUrl, WebviewWindow, WebviewWindowBuilder,
    WindowEvent,
};
use tauri_plugin_autostart::{MacosLauncher, ManagerExt};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;

const USER_AGENT: &str = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) ZehinDesktop/";

const HIDDEN: &str = "--hidden";

const CONTEXT_MENU: &str = r#"
addEventListener("contextmenu", (event) => {
  const selection = getSelection()
  const selected = !selection.isCollapsed && selection.containsNode(event.target, true)

  if (!selected && !event.target.closest("input, textarea")) event.preventDefault()
})
"#;

struct Home(Url);

#[derive(Default)]
struct Server(Mutex<Option<Url>>);

#[tauri::command]
fn saved_address(app: AppHandle) -> Option<String> {
    fs::read_to_string(address_file(&app)).ok()
}

#[tauri::command]
fn connect(app: AppHandle, address: String) -> Result<(), String> {
    let url = Url::parse(&address)
        .map_err(|_| "Enter the full address, for example https://zehin.example.com")?;

    let local = matches!(url.host_str(), Some("localhost" | "127.0.0.1"));
    if url.scheme() != "https" && !(url.scheme() == "http" && local) {
        return Err("The address must start with https://".into());
    }

    let file = address_file(&app);
    fs::create_dir_all(file.parent().expect("config folder"))
        .and_then(|_| fs::write(&file, url.as_str()))
        .map_err(|error| error.to_string())?;

    trust(&app, &url).map_err(|error| error.to_string())?;

    main_window(&app)
        .navigate(url)
        .map_err(|error| error.to_string())
}

#[tauri::command]
fn show_window(app: AppHandle) {
    show(&app)
}

fn main() {
    tauri::Builder::default()
        .manage(restart_env())
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            show(app)
        }))
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_autostart::init(
            MacosLauncher::LaunchAgent,
            Some(vec![HIDDEN]),
        ))
        .plugin(
            tauri_plugin_opener::Builder::new()
                .open_js_links_on_click(false)
                .build(),
        )
        .plugin(tauri_plugin_process::init())
        .manage(Server::default())
        .invoke_handler(tauri::generate_handler![
            saved_address,
            connect,
            show_window
        ])
        .setup(|app| {
            if !tauri::is_dev() {
                app.handle()
                    .plugin(tauri_plugin_updater::Builder::new().build())?;
            }

            let navigating = app.handle().clone();
            let opening = app.handle().clone();
            let user_agent = format!("{USER_AGENT}{}", app.package_info().version);
            let hidden = std::env::args().any(|arg| arg == HIDDEN);

            let window = WebviewWindowBuilder::new(app, "main", WebviewUrl::default())
                .title("Zehin AI")
                .inner_size(1200.0, 800.0)
                .min_inner_size(380.0, 560.0)
                .visible(!hidden)
                .user_agent(&user_agent)
                .initialization_script(CONTEXT_MENU)
                .disable_drag_drop_handler()
                .on_navigation(move |url| stays_inside(&navigating, url))
                .on_new_window(move |url, _features| {
                    if is_inside(&opening, &url) {
                        return NewWindowResponse::Allow;
                    }

                    let _ = opening.opener().open_url(url.as_str(), None::<&str>);
                    NewWindowResponse::Deny
                })
                .build()?;

            remember_frame(&window)?;

            app.manage(Home(window.url()?));

            let opened = app.handle().clone();
            app.notification().on_action(move |performed| {
                if performed.action_id() == "tap" {
                    show(&opened);
                    let _ =
                        main_window(&opened).eval("window.dispatchEvent(new Event('zehin-alert'))");
                }
            })?;

            let at_login = CheckMenuItem::with_id(
                app,
                "login",
                "Launch at Login",
                true,
                app.autolaunch().is_enabled().unwrap_or(false),
                None::<&str>,
            )?;

            let menu = Menu::with_items(
                app,
                &[
                    &MenuItem::with_id(app, "open", "Open Zehin AI", true, None::<&str>)?,
                    &at_login,
                    &MenuItem::with_id(app, "change", "Change Server…", true, None::<&str>)?,
                    &PredefinedMenuItem::separator(app)?,
                    &MenuItem::with_id(app, "quit", "Quit", true, None::<&str>)?,
                ],
            )?;

            TrayIconBuilder::new()
                .icon_templated(tauri::include_image!("icons/tray.png"))
                .menu(&menu)
                .on_menu_event(move |app, event| match event.id.as_ref() {
                    "open" => show(app),
                    "login" => launch_at_login(app, &at_login),
                    "change" => change_server(app),
                    "quit" => app.exit(0),
                    _ => {}
                })
                .build(app)?;

            Ok(())
        })
        .on_window_event(|window, event| {
            if let WindowEvent::CloseRequested { api, .. } = event
                && window.label() == "main"
            {
                api.prevent_close();
                let _ = window.hide();
            }
        })
        .build(tauri::generate_context!())
        .expect("Zehin AI could not start")
        .run(|app, event| {
            if let RunEvent::Reopen { .. } = event {
                show(app);
            }
        });
}

fn trust(app: &AppHandle, server: &Url) -> tauri::Result<()> {
    let origin = server.origin().ascii_serialization();

    app.add_capability(
        CapabilityBuilder::new(format!("server-{origin}"))
            .remote(origin)
            .local(false)
            .window("main")
            .permission("notification:default")
            .permission("updater:default")
            .permission("process:allow-restart"),
    )?;

    *app.state::<Server>().0.lock().expect("server address") = Some(server.clone());
    Ok(())
}

fn stays_inside(app: &AppHandle, url: &Url) -> bool {
    if is_inside(app, url) {
        return true;
    }

    let _ = app.opener().open_url(url.as_str(), None::<&str>);
    false
}

fn is_inside(app: &AppHandle, url: &Url) -> bool {
    let home = app
        .try_state::<Home>()
        .is_none_or(|home| same_origin(&home.0, url));

    let server = app
        .state::<Server>()
        .0
        .lock()
        .expect("server address")
        .as_ref()
        .is_some_and(|server| same_origin(server, url));

    home || server || url.scheme() == "about"
}

fn same_origin(one: &Url, other: &Url) -> bool {
    one.scheme() == other.scheme()
        && one.host_str() == other.host_str()
        && one.port_or_known_default() == other.port_or_known_default()
}

fn launch_at_login(app: &AppHandle, item: &CheckMenuItem<tauri::Wry>) {
    let launcher = app.autolaunch();

    let changed = if launcher.is_enabled().unwrap_or(false) {
        launcher.disable()
    } else {
        launcher.enable()
    };

    if changed.is_ok() {
        let _ = item.set_checked(launcher.is_enabled().unwrap_or(false));
    }
}

fn show(app: &AppHandle) {
    let window = main_window(app);

    let _ = window.unminimize();
    let _ = window.show();
    let _ = window.set_focus();
}

fn change_server(app: &AppHandle) {
    let mut form = app.state::<Home>().0.clone();
    form.set_fragment(Some("change"));

    let _ = main_window(app).navigate(form);

    show(app);
}

fn remember_frame(window: &WebviewWindow) -> tauri::Result<()> {
    let native = unsafe { &*(window.ns_window()? as *mut NSWindow) };
    native.setFrameAutosaveName(&NSWindowFrameAutosaveName::from_str("main"));

    Ok(())
}

fn restart_env() -> Env {
    let mut env = Env::default();
    env.args_os.retain(|arg| arg != HIDDEN);

    env
}

fn main_window(app: &AppHandle) -> WebviewWindow {
    app.get_webview_window("main").expect("main window")
}

fn address_file(app: &AppHandle) -> PathBuf {
    app.path()
        .app_config_dir()
        .expect("config folder")
        .join("server-address")
}
