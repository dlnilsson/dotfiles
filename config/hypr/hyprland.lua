-- Hyprland Lua Configuration
-- Converted from hyprland.conf
-- https://wiki.hypr.land/Configuring/Start/

hl.monitor({ output = "desc:Dell Inc. DELL P2717H 4P9HC84RB85S", mode = "1920x1080@60.0", position = "0x0", scale = 1.0 })
hl.monitor({ output = "desc:LG Electronics LG ULTRAGEAR 011NTLE3V064", mode = "3440x1440@99.99", position = "0x0", scale = 1.0 })
hl.monitor({ output = "desc:Lenovo Group Limited 0x403D", mode = "highres", position = "auto", scale = 1.0 })
hl.monitor({ output = "desc:AOC CU34E4CV ZO0RBHA000849", mode = "3440x1440@100.00", position = "0x0", scale = 1.0 })
hl.monitor({ output = "desc:AOC CU34E4CV ZO0RBHA000861", mode = "3440x1440@100.00", position = "0x0", scale = 1.0 })


local terminal = "kitty"
local menu = "noctalia msg panel-toggle launcher"


local function load_env()
    local path = os.getenv("PATH") or ""
    local gobin = os.getenv("HOME") .. "/go/bin"
    if not path:find(gobin, 1, true) then
        hl.env("PATH", gobin .. ":" .. path)
    end

    local secrets = io.open(os.getenv("HOME") .. "/.secrets")
    if secrets then
        for line in secrets:lines() do
            local k, v = line:match("^export%s+(EF_[%w_]+)=[\"']?(.-)[\"']?$")
            if k then hl.env(k, v) end
        end
        secrets:close()
    end
end

load_env()

hl.on("hyprland.start", function()
    load_env()
    -- hl.exec_cmd("pkill waybar; waybar &")
    hl.exec_cmd("dbus-update-activation-environment --systemd"
        .. " WAYLAND_DISPLAY DISPLAY HYPRLAND_INSTANCE_SIGNATURE XDG_SESSION_ID PATH"
        .. " XDG_CURRENT_DESKTOP XDG_SESSION_DESKTOP XDG_SESSION_TYPE XCURSOR_SIZE HYPRCURSOR_SIZE"
        .. " GDK_BACKEND QT_QPA_PLATFORM QT_QPA_PLATFORMTHEME CLUTTER_BACKEND GTK_THEME"
        .. " SDL_VIDEODRIVER MOZ_ENABLE_WAYLAND ELECTRON_OZONE_PLATFORM_HINT OZONE_PLATFORM"
        .. " && systemctl --user start --no-block noctalia.service")
    hl.exec_cmd("blueman-applet")
    hl.exec_cmd("flameshot")
    hl.exec_cmd("hyprpm reload --notify")
    hl.exec_cmd("iwgtk --indicators")
    hl.exec_cmd("caffeine start")
    hl.exec_cmd([[gsettings set org.gnome.desktop.interface gtk-theme "Nordic"]])
    hl.exec_cmd([[gsettings set org.gnome.desktop.interface color-scheme "prefer-dark"]])
    -- Re-sync power mode after reboot: its state file is cleared, but app settings persist.
    hl.exec_cmd("/home/daniel/.dotfiles/bin/power_saver --auto")
end)

local login_window_titles = {
    ["Google accounts"] = true,
    ["Google accounts — Zen Browser"] = true,
    ["Google Accounts"] = true,
    ["Google Accounts — Zen Browser"] = true,
    ["Google Accounts - Chromium"] = true,
    ["Google accounts - Chromium"] = true,
    ["Sign in – Google accounts"] = true,
    ["Sign in – Google Accounts"] = true,
    ["Sign in – Google accounts — Zen Browser"] = true,
    ["Sign in - Google Accounts — Zen Browser"] = true,
    ["Sign in - Google Accounts - Chromium"] = true,
    ["Sign in – Google accounts - Chromium"] = true,
    ["Zed — Settings"] = true,
}

hl.on("window.open", function(w)
    if not login_window_titles[w.title] then return end

    hl.dispatch(hl.dsp.window.float({ action = "set", window = w }))
    hl.dispatch(hl.dsp.window.center({ window = w }))
end)

local browsers = {
    { class = "firefox", initial_title = "Mozilla Firefox" },
    { class = "zen", initial_title = "Zen Browser" },
}

hl.on("window.open", function(w)
    local browser
    for _, candidate in ipairs(browsers) do
        if w.class == candidate.class and w.initial_title == candidate.initial_title then
            browser = candidate
            break
        end
    end
    if not browser then return end

    local browser_windows = hl.get_windows({ class = browser.class })
    if #browser_windows <= 1 then return end

    hl.dispatch(hl.dsp.window.float({ action = "set", window = w }))

    local sub
    sub = hl.on("window.title", function(tw)
        if tw.address ~= w.address then return end
        if tw.title == ""
            or tw.title == browser.initial_title
            or tw.title == "about:blank"
            or (tw.title:match("^about:")
                and tw.title:sub(-#browser.initial_title) == browser.initial_title) then return end

        sub:remove()

        if tw.title:match("^Extension:") then
            hl.dispatch(hl.dsp.window.resize({ x = 800, y = 600, window = tw }))
            hl.dispatch(hl.dsp.window.center({ window = tw }))
            hl.dispatch(hl.dsp.focus({ window = tw }))
        elseif login_window_titles[tw.title] then
            hl.dispatch(hl.dsp.window.center({ window = tw }))
        else
            hl.dispatch(hl.dsp.window.float({ action = "unset", window = tw }))
        end
    end)
end)

-- Picture-in-Picture: move to top-right of its monitor. Float + pin come from
local pip_right_padding = 2
local pip_y_position = 20

-- Browser screen-sharing indicator ("<site> is sharing a window.") gets the same treatment.
-- It is a small popup (about 500x64); check size to avoid false positives.
-- Not idle inhibit: the meet.google.com indicator does not inhibit idle.
local function is_sharing_indicator(w)
    return w.class == ""
        and w.size.x <= 800 and w.size.y <= 150
        and w.title:match(" is sharing .+%.$") ~= nil
end

local function move_top_right(w)
    local m = w.monitor
    if not m then return end

    -- Dispatchers below warp the cursor to the PiP window; suppress warps while they run
    local no_warps = hl.get_config("cursor:no_warps")
    hl.config({ cursor = { no_warps = true } })

    -- float/pin dispatchers toggle; guard so the "pip" rule's state is not undone
    if not w.floating then
        hl.dispatch(hl.dsp.window.float({ action = "set", window = w }))
    end
    if not w.pinned then
        hl.dispatch(hl.dsp.window.pin({ window = w }))
    end
    hl.dispatch(hl.dsp.window.move({
        x = m.x + m.width - w.size.x - pip_right_padding,
        y = m.y + math.max(pip_y_position, math.floor(m.height * 2 / 100)),
        window = w,
    }))

    hl.config({ cursor = { no_warps = no_warps } })
end

-- Google Meet picture-in-picture: "Meet – abc-defg-hij", without the " - Google Chrome" suffix of the tab window.
local function is_meet_pip(w)
    return (w.class == "google-chrome" or w.class == "chromium")
        and w.title:match("^Meet – %l%l%l%-%l%l%l%l%-%l%l%l$") ~= nil
end

hl.on("window.open", function(w)
    if w.title:match("^Picture[- ]in[- ]Picture$") then
        move_top_right(w)
        return
    end

    -- Final size is not set yet at open; move shortly after.
    if is_meet_pip(w) then
        hl.timer(function()
            local cw = hl.get_window(w)
            if cw then move_top_right(cw) end
        end, { timeout = 500, type = "oneshot" })
        return
    end

    -- Final size is not set yet at open; check again shortly after.
    if w.class ~= "" or not w.title:match(" is sharing ") then return end
    hl.timer(function()
        local cw = hl.get_window(w)
        if not (cw and is_sharing_indicator(cw)) then return end
        for prop, value in pairs({ border_size = "0", rounding = "0", no_dim = "1", no_shadow = "1" }) do
            hl.dispatch(hl.dsp.window.set_prop({ prop = prop, value = value, window = cw }))
        end
        move_top_right(cw)
    end, { timeout = 500, type = "oneshot" })
end)

-- Do Not Disturb while screen sharing; restore the previous state when sharing ends.
-- The share picker briefly captures every window for previews, so count active captures
-- and act only once the state has been stable for a moment.
-- One counter, not keyed by name: a shared window's title can change between start and stop.
local screenshares = 0
local dnd_before
local dnd_timer

local function update_dnd()
    local sharing = screenshares > 0
    if sharing and not dnd_before then
        local p = io.popen("noctalia msg notification-dnd-status")
        dnd_before = p and p:read("*l") == "on" and "on" or "off"
        if p then p:close() end
        hl.exec_cmd("noctalia msg notification-dnd-set on")
    elseif not sharing and dnd_before then
        hl.exec_cmd("noctalia msg notification-dnd-set " .. dnd_before)
        dnd_before = nil
    end
end

hl.on("screenshare.state", function(active)
    screenshares = math.max(0, screenshares + (active and 1 or -1))
    if dnd_timer then dnd_timer:set_enabled(false) end
    dnd_timer = hl.timer(update_dnd, { timeout = 2000, type = "oneshot" })
end)

-- Keep a monitor enabled: when the last external monitor is unplugged,
-- enable the builtin display again.
local builtin_monitor = "eDP-1"

local function enable_monitor(name)
    hl.monitor({ output = name, mode = "highres", position = "auto", scale = 1.0, disabled = false })
end

local function ensure_monitor_enabled()
    local monitors = hl.get_monitors({ all = true })
    -- An empty list tells us nothing, so leave that state alone.
    if #monitors == 0 then return end
    for _, m in ipairs(monitors) do
        if m.name ~= "FALLBACK" and m.enabled then return end
    end
    enable_monitor(builtin_monitor)
end

local monitor_removed_timer
hl.on("monitor.removed", function()
    -- The kitty quick-access panel loses its layer surface with its monitor and
    -- cannot recreate it; kill it so the next toggle starts a fresh one.
    hl.exec_cmd("pkill -f 'app-id=kitty-quick-access'")
    -- Several monitors can be removed at once; check once they are all gone.
    if monitor_removed_timer then monitor_removed_timer:set_enabled(false) end
    monitor_removed_timer = hl.timer(ensure_monitor_enabled, { timeout = 7000, type = "oneshot" })
end)

hl.on("monitor.added", function(added)
    for _, m in ipairs(hl.get_monitors({ all = true })) do
        if added and m.name == added.name
            and m.name ~= builtin_monitor and m.name ~= "FALLBACK"
            and (not m.enabled or m.width == 0 or m.height == 0) then
            enable_monitor(m.name)
            return
        end
    end
    ensure_monitor_enabled()
end)



-- Runs on every reload
-- hl.exec_cmd("pkill waybar; waybar &")


hl.env("XCURSOR_SIZE", "24")
hl.env("HYPRCURSOR_SIZE", "24")
hl.env("GDK_BACKEND", "wayland,x11,*")
hl.env("QT_QPA_PLATFORM", "wayland;xcb")
hl.env("QT_QPA_PLATFORMTHEME", "qt6ct")
-- hl.env("QT_QPA_PLATFORMTHEME", "xdgdesktopportal")
-- hl.env("GTK_USE_PORTAL", "1")
hl.env("CLUTTER_BACKEND", "wayland")
hl.env("GTK_THEME", "Nord")
hl.env("SDL_VIDEODRIVER", "wayland")
hl.env("MOZ_ENABLE_WAYLAND", "1")
hl.env("ELECTRON_OZONE_PLATFORM_HINT", "wayland")
hl.env("OZONE_PLATFORM", "wayland")
hl.env("XDG_SESSION_TYPE", "wayland")
hl.env("XDG_CURRENT_DESKTOP", "Hyprland")
hl.env("XDG_SESSION_DESKTOP", "Hyprland")


hl.config({
    ecosystem = {
        no_donation_nag = true,
        enforce_permissions = true,
    },
    -- Don't switch monitors to HDR/wide gamut when a fullscreen app requests it.
    -- Displays run 8-bit, so Hyprland warns "wide color gamut is enabled but the
    -- display is not in 10-bit mode".
    -- For real HDR instead: add bitdepth = 10 and cm = "hdr" to the LG monitor
    -- line. Only helps if the monitor and cable support 10-bit at 3440x1440@100.
    render = {
        cm_auto_hdr = 0,
    },
})

hl.permission("/usr/(bin|local/bin)/grim", "screencopy", "allow")
hl.permission("^/usr/bin/noctalia$", "screencopy", "allow")
hl.permission("/usr/(lib|libexec|lib64)/xdg-desktop-portal-hyprland", "screencopy", "ask")
hl.permission("/usr/(bin|local/bin)/hyprpm", "plugin", "allow")
hl.permission("/usr/bin/swaylock", "screencopy", "allow")
hl.permission("/usr/bin/hyprpicker", "screencopy", "allow")
hl.permission("/usr/bin/hyprland-preview-share-picker", "screencopy", "allow")
hl.permission("^omkbd-ergodash-rev1\\.2$", "keyboard", "allow")
hl.permission("^yubico-yubikey-otp\\+fido\\+ccid$", "keyboard", "allow")
hl.permission("hl-virtual-keyboard-wtype", "keyboard", "allow")
hl.permission("^omkbd-ergodash-rev1\\.2-(consumer-control|system-control)$", "keyboard", "allow")
hl.permission("^dygma-defy-keyboard-1$", "keyboard", "allow")
hl.permission("^dygma-defy-keyboard$", "keyboard", "allow")
hl.permission("^dygma-defy-mouse$", "keyboard", "allow")
hl.permission("^at-translated-set-2-keyboard$", "keyboard", "allow")
hl.permission("^thinkpad-extra-buttons$", "keyboard", "allow")
hl.permission("^logitech-usb-receiver(-consumer-control|-system-control)?$", "keyboard", "allow")
hl.permission("^ktmicro-kt-usb-audio(-consumer-control)?$", "keyboard", "allow")
hl.permission("^keyd-virtual-keyboard$", "keyboard", "allow")
hl.permission("^hl-virtual-keyboard-noctalia$", "keyboard", "allow")
hl.permission("^logitech-wireless-mouse-mx-master-3$", "keyboard", "allow")
hl.permission("^logiops-virtual-input$", "keyboard", "allow")
hl.permission("^openlogi-action-injector$", "keyboard", "allow")
hl.permission("^(video-bus|power-button|sleep-button|dp-1|dp-2)$", "keyboard", "allow")
-- Anything else (not currently plugged in) will prompt
hl.permission(".*", "keyboard", "ask")

hl.config({
    cursor = {
        hide_on_key_press = true,
    },

    general = {
        gaps_in = 5,
        gaps_out = 10,

        border_size = 2,

        col = {
            active_border          = { colors = { "rgba(88c0d0ee)", "rgba(8fbcbbee)" }, angle = 30 },
            inactive_border        = "rgba(595959aa)",
            nogroup_border         = "rgba(595959aa)",
            nogroup_border_active  = { colors = { "rgba(88c0d0ee)", "rgba(8fbcbbee)" }, angle = 30 },
        },

        resize_on_border = true,
        allow_tearing = false,
        layout = "dwindle",
    },

    layout = {
        single_window_aspect_ratio = { 16, 9 },
        single_window_aspect_ratio_tolerance = 0.0
    },

    group = {
        col = {
            border_active   = "rgba(33ccffee)",
            border_inactive = "rgba(222222aa)",
        },
        groupbar = {
            enabled                  = true,
            render_titles            = true,
            height                   = 22,
            text_color               = "rgba(ffffffee)",
            font_size                = 12,
            font_family              = "monospace",
            font_weight_active       = "ultraheavy",
            font_weight_inactive     = "normal",
            indicator_height         = 0,
            indicator_gap            = 5,
            gaps_in                  = 5,
            gaps_out                 = 0,
            gradients                = true,
            gradient_rounding        = 0,
            gradient_round_only_edges = false,
        },
    },

    decoration = {
        rounding       = 10,
        rounding_power = 2,

        active_opacity   = 1.0,
        inactive_opacity = 1.0,
        dim_inactive     = true,
        dim_strength     = 0.05,

        wobble = {
            enabled = true,
        },

        shadow = {
            enabled      = true,
            range        = 4,
            render_power = 3,
            color        = "rgba(1a1a1aee)",
        },

        blur = {
            enabled            = true,
            size               = 8,
            noise              = 0.0,
            vibrancy           = 0.1696,
            vibrancy_darkness  = 0.3,
            passes             = 3,
            new_optimizations  = true,
            ignore_opacity     = true,
        },
    },
})


hl.config({
    animations = {
        enabled = true,
    },
})

hl.curve("easeOutQuint",              { type = "bezier", points = { { 0.23, 1 },    { 0.32, 1 }    } })
hl.curve("easeInOutCubic",            { type = "bezier", points = { { 0.65, 0.05 }, { 0.36, 1 }    } })
hl.curve("linear",                    { type = "bezier", points = { { 0, 0 },       { 1, 1 }       } })
hl.curve("almostLinear",              { type = "bezier", points = { { 0.5, 0.5 },   { 0.75, 1.0 }  } })
hl.curve("quick",                     { type = "bezier", points = { { 0.15, 0 },    { 0.1, 1 }     } })
hl.curve("md3_accel",                 { type = "bezier", points = { { 0.05, 0.7 },  { 0.1, 1 }     } })
hl.curve("easeInOutElasticApprox",    { type = "bezier", points = { { 0.68, -0.55 },{ 0.27, 1.55 } } })

hl.animation({ leaf = "global",        enabled = true,  speed = 10,   bezier = "default" })
hl.animation({ leaf = "border",        enabled = true,  speed = 5.39, bezier = "easeOutQuint" })
hl.animation({ leaf = "windows",       enabled = true,  speed = 1.79, bezier = "easeOutQuint" })
hl.animation({ leaf = "windowsMove",   enabled = true,  speed = 2.5,  bezier = "easeInOutCubic" })
hl.animation({ leaf = "windowsIn",     enabled = true,  speed = 1.5,  bezier = "easeOutQuint",    style = "gnomed" })
hl.animation({ leaf = "windowsOut",    enabled = true,  speed = 1.5,  bezier = "easeInOutCubic",  style = "gnomed" })
hl.animation({ leaf = "fadeIn",        enabled = true,  speed = 0.73, bezier = "almostLinear" })
hl.animation({ leaf = "fadeOut",       enabled = true,  speed = 0.46, bezier = "almostLinear" })
hl.animation({ leaf = "fade",          enabled = true,  speed = 0.03, bezier = "quick" })
hl.animation({ leaf = "layers",        enabled = true,  speed = 3.81, bezier = "easeOutQuint" })
hl.animation({ leaf = "layersIn",      enabled = true,  speed = 4,    bezier = "easeOutQuint",    style = "fade" })
hl.animation({ leaf = "layersOut",     enabled = true,  speed = 1.5,  bezier = "linear",          style = "fade" })
hl.animation({ leaf = "fadeLayersIn",  enabled = true,  speed = 1.79, bezier = "almostLinear" })
hl.animation({ leaf = "fadeLayersOut", enabled = true,  speed = 1.39, bezier = "almostLinear" })
hl.animation({ leaf = "workspaces",    enabled = true,  speed = 1.94, bezier = "almostLinear",    style = "fade" })
hl.animation({ leaf = "workspacesIn",  enabled = true,  speed = 1.21, bezier = "almostLinear",    style = "fade" })
hl.animation({ leaf = "workspacesOut", enabled = true,  speed = 1.94, bezier = "almostLinear",    style = "fade" })
hl.animation({ leaf = "zoomFactor",    enabled = true,  speed = 7,    bezier = "quick" })
-- hl.animation({ leaf = "hyprfocusIn",  enabled = true, speed = 1.7, bezier = "md3_accel" })
-- hl.animation({ leaf = "hyprfocusOut", enabled = true, speed = 1.7, bezier = "md3_accel" })


-- "Smart gaps" / "No gaps when only"
hl.workspace_rule({ workspace = "w[tv1]", gaps_out = 0, gaps_in = 0 })
hl.workspace_rule({ workspace = "f[1]",   gaps_out = 0, gaps_in = 0 })

hl.window_rule({
    name  = "no-gaps-wtv1-border",
    match = { float = false, workspace = "w[tv1]s[false]" },
    border_size = 0,
})
hl.window_rule({
    name  = "no-gaps-wtv1-rounding",
    match = { float = false, workspace = "w[tv1]s[false]" },
    rounding = 0,
})
hl.window_rule({
    name  = "no-gaps-f1-border",
    match = { float = false, workspace = "f[1]s[false]" },
    border_size = 0,
})
hl.window_rule({
    name  = "no-gaps-f1-rounding",
    match = { float = false, workspace = "f[1]s[false]" },
    rounding = 0,
})

-- Gromit-mpx annotation special workspace
hl.workspace_rule({ workspace = "special:gromit", gaps_in = 0, gaps_out = 0 })

hl.on("workspace.created", function(ws)
    if ws.name == "special:gromit" and ws.is_empty then
        hl.exec_cmd("gromit-mpx -a")
    end
end)


hl.window_rule({
  name    = "plezy-video",
  match   = { class = "^(com\\.edde746\\.plezy)$" },
  no_blur   = true,
  no_dim    = true,
  no_anim   = true,
  no_shadow = true,
  -- Keep the video subsurface visible when Plezy fills the screen.
  opacity = "0.999 override 0.999 override 0.999 override",
})


hl.window_rule({
    name  = "pip",
    match = { title = "^(Picture in Picture|Picture-in-Picture)$" },
    float       = true,
    opacity     = "1.0 1.0",
    no_blur     = true,
    border_size = 0,
    no_dim      = true,
    no_anim     = true,
    no_shadow   = true,
    rounding    = 0,
    pin         = true,
})

-- suppress_event only applies at map, so it cannot be set from the delayed sharing-indicator check.
hl.window_rule({
    name  = "sharing-indicator",
    match = { class = "^$", title = " is sharing .+\\.$" },
    suppress_event = "fullscreen",
})

hl.window_rule({
    name  = "meet-pip",
    match = { class = "^(google-chrome|chromium)$", title = "^Meet – [a-z]{3}-[a-z]{4}-[a-z]{3}$" },
    float          = true,
    border_size    = 0,
    no_dim         = true,
    no_shadow      = true,
    rounding       = 0,
    suppress_event = "fullscreen",
})

hl.window_rule({
    match = { class = "dev.noctalia.Noctalia" },
    float = true,
    size = { 1080, 920 },
})

hl.window_rule({
    name  = "system-utils-float",
    match = { class = "^(org.twosheds.iwgtk|blueman-manager|com.saivert.pwvucontrol|org.pulseaudio.pavucontrol|iwgtk)$" },
    float = true,
})

hl.window_rule({
    name  = "openwave-float",
    match = { class = "^(com\\.github\\.openwave)$" },
    float = true,
    center = true,
})

hl.window_rule({
    name        = "openlogi-action-ring",
    match       = { class = "^(openlogi-action-ring)$" },
    float       = true,
    border_size = 0,
    center = true,
})

hl.window_rule({
    name   = "ef-usage",
    match  = { class = "^(ef-usage)$" },
    float  = true,
    center = true,
    size   = "1386 749",
})

hl.window_rule({
    name  = "tag-browser",
    match = { class = "^(zen|chromium|Chromium|firefox|Opera|vivaldi-stable)$" },
    tag   = "browser",
})

hl.window_rule({
    name  = "terminal",
    match = { class = "(Alacritty|kitty|com.mitchellh.ghostty)" },
    tag   = "terminal",
    no_wobble = true,
})

hl.window_rule({
    name  = "starship",
    match = { tag = "starship" },
    float           = true,
    center          = true,
    no_screen_share = true,
    size            = "1024 768",
})

hl.window_rule({
    name    = "zed",
    match   = { class = "^(dev\\.zed\\.Zed)$" },
    opacity = "1.0 1.0",
    -- opacity = "0.98 0.98",
})

hl.window_rule({
    name  = "sensitive-apps-noscreenshare",
    match = { class = "^(discord|Proton Mail|Bitwarden|1Password|org.gnome.seahorse.Application)$" },
    no_screen_share = true,
})

hl.window_rule({
    name  = "vlc-float",
    match = { class = "^(vlc)$" },
    float = true,
})

hl.window_rule({
    name           = "suppress-event-maximize",
    match          = { class = ".*" },
    suppress_event = "maximize",
})

hl.window_rule({
    name    = "firefox-no-blur",
    match   = { class = "^(firefox)$" },
    no_blur = true,
})

hl.window_rule({
    name  = "nofocus-empty-xwayland",
    match = {
        class      = "^$",
        title      = "^$",
        xwayland   = true,
        fullscreen = false,
    },
    no_focus = true,
})

hl.window_rule({
    name  = "slack-pin",
    match = { class = "^(Slack)$", title = "^(Slack)$" },
    pin   = true,
})

hl.window_rule({
    name  = "flameshot",
    match = { class = "flameshot" },
    float       = true,
    no_anim     = true,
    no_wobble   = true,
    border_size = 0,
    rounding    = 0,
})

hl.window_rule({
    name  = "meeting",
    match = { tag = "^(meeting)$" },
    float          = true,
    no_blur        = true,
    opacity        = "1.0 1.0",
    border_size    = 0,
    no_dim         = true,
    no_shadow      = true,
    rounding       = 0,
    suppress_event = "fullscreen",
    animation      = "popin",
})

hl.window_rule({
    name  = "xwayland-video-bridge-fixes",
    match = { class = "xwaylandvideobridge" },
    no_initial_focus = true,
    no_focus         = true,
    no_anim          = true,
    no_blur          = true,
    max_size         = "1 1",
    opacity          = "0.0",
})

-- JetBrains IDE fixes
-- https://github.com/hyprwm/Hyprland/issues/1947#issuecomment-2690914693
hl.window_rule({
    name  = "jetbrains-float-focus",
    match = { class = "^(jetbrains-.*)$", float = true },
    focus_on_activate = true,
})

hl.window_rule({
    name  = "jetbrains-fix-splashscreen-focus-takeovers",
    match = { class = "^(jetbrains-.*)$", title = "^(splash)$", float = true },
    float       = true,
    no_focus    = true,
    border_size = 0,
})

hl.window_rule({
    name  = "jetbrains-fix-popups",
    match = { class = "^(jetbrains-.*)$", title = "^( )$", float = true },
    center       = true,
    stay_focused = true,
    border_size  = 0,
})

hl.window_rule({
    name  = "jetbrains-fix-autocomplete-flicker",
    match = { class = "^(jetbrains-.*)$", title = "^(win.*)$", float = true },
    no_initial_focus = true,
})

hl.window_rule({
    name  = "xdg-desktop-portal-gtk",
    match = { class = "^([Xx]dg-desktop-portal-gtk)$" },
    float       = true,
    center      = true,
    no_blur     = true,
    rounding    = 0,
    border_size = 0,
    no_shadow   = true,
    size        = "900 600",
})

hl.window_rule({
    name  = "electron-file-dialogs",
    match = { class = "^(electron|chromium|slack)$", title = "^(Save (As|File)|Open Files?)$" },
    float       = true,
    center      = true,
    no_blur     = true,
    border_size = 0,
    size        = "900 600",
})

hl.window_rule({
    name  = "localsend-dialogs",
    match = { class = "^(localsend)$", title = "^(Open File|Choose Directory)$" },
    float  = true,
    center = true,
})

hl.window_rule({
    name  = "firefox-empty-title",
    match = { class = "^(zen|firefox)$", title = "^$" },
    float  = true,
    center = true,
    size   = "900 600",
})

hl.window_rule({
    name  = "little-zen",
    match = { class = "^(zen)$", initial_title = "^(Little Zen)$" },
    float  = true,
    center = true,
})

hl.window_rule({
    name  = "firefox-about",
    match = { class = "^(zen|firefox)$", title = "^About Mozilla Firefox\\b" },
    float  = true,
    center = true,
    size   = "900 600",
})

hl.window_rule({
    name  = "slack-images",
    match = { class = "^(Slack|slack)$", title = "\\.(png|PNG|jpg|JPG|jpeg|JPEG)$" },
    float  = true,
    center = true,
})

hl.layer_rule({
  name = "noctalia",
  match = {
    namespace = "^noctalia-(bar-.+|notification|dock|panel|attached-panel|osd|window-switcher)$",
  },
  no_anim = true,
  ignore_alpha = 0.5,
  blur = true,
  blur_popups = true,
})

hl.layer_rule({
    name  = "noctalia-notification",
    match = { namespace = "^noctalia-notification$" },
    no_screen_share = true,
})

hl.layer_rule({
    name  = "rofi",
    match = { namespace = "rofi" },
    dim_around = true,
})

hl.layer_rule({
    name = "kitty-quick-access",
    match = { namespace = "^kitty-quick-access$" },
    animation = "slide top",
})


-- Plugin config (uncomment when plugins are loaded)
-- hl.config({
--     plugin = {
--         hyprwinwrap = {
--             class = "kitty-bg",
--             title = "kitty-bg",
--         },
--         hyprexpo = {
--             columns          = 3,
--             gap_size         = 5,
--             bg_col           = "rgba(3b42522a)",
--             workspace_method = "first 1",
--             skip_empty       = true,
--         },
--     },
-- })


hl.config({
    dwindle = {
        preserve_split              = true,
        smart_split                 = true,
        permanent_direction_override = true,
        split_width_multiplier       = 2.0,
        force_split = 2
    },

    master = {
        new_status = "master",
    },

    scrolling = {
        fullscreen_on_one_column = true,
        column_width             = 0.9,
        direction                = "right",
    },
})


hl.config({
    misc = {
        allow_session_lock_restore = true,
        focus_on_activate        = true,
        disable_splash_rendering = true,
        force_default_wallpaper  = 0,
        disable_hyprland_logo    = false,
        font_family              = "JetBrainsMono Nerd Font Mono",
        vrr = 1
    },

    binds = {
        scroll_event_delay = 50,
    },
})


hl.config({
    input = {
        kb_layout  = "se",
        kb_variant = "",
        kb_model   = "",
        kb_options = "",
        kb_rules   = "",

        follow_mouse = 1,
        sensitivity  = 0,

        touchpad = {
            natural_scroll = false,
        },
    },
})

hl.device({ name = "omkbd-ergodash-rev1.2", kb_layout = "eu" })
hl.device({ name = "dygma-defy-keyboard",   kb_layout = "eu" })
hl.device({ name = "dygma-defy-keyboard-1", kb_layout = "eu" })


local mainMod = "SUPER"

-- Scrolling layout binds
-- hl.bind(mainMod .. " + period",         hl.dsp.layout("move +col"))
hl.bind(mainMod .. " + period",         hl.dsp.layout("togglesplit"))
-- hl.bind(mainMod .. " + comma",          hl.dsp.layout("move -col"))
hl.bind(mainMod .. " + comma",          hl.dsp.layout("swapsplit"))
hl.bind(mainMod .. " + SHIFT + period", hl.dsp.layout("swapcol r"))
hl.bind(mainMod .. " + SHIFT + comma",  hl.dsp.layout("swapcol l"))

-- Core binds
hl.bind(mainMod .. " + Return",       hl.dsp.exec_cmd(terminal))
hl.bind("SUPER + SHIFT + Q",          hl.dsp.window.close())

-- Kitty quick-access terminal
hl.bind(mainMod .. " + TAB", hl.dsp.exec_cmd(
    "kitten panel --toggle-visibility --single-instance --instance-group=quick-access " ..
    "--edge=top --layer=overlay --lines=25 --app-id=kitty-quick-access " ..
    "--focus-policy=exclusive --exclusive-zone=-1 --override-exclusive-zone " ..
    "--override=background_opacity=1.0 " ..
    "tmux new-session -A -s quick-access"
))

hl.bind(mainMod .. " + B", function()
    local w = hl.get_active_window()
    if not w then return end

    if w.floating then
        hl.dispatch(hl.dsp.window.float({ action = "unset", window = w }))
    else
        hl.dispatch(hl.dsp.window.float({ action = "set", window = w }))
        -- largest 16:9 box that fits in 90% of the monitor's logical size
        local m = w.monitor or hl.get_active_monitor()
        local max_x = m.width / m.scale * 0.9
        local max_y = m.height / m.scale * 0.9
        local y = math.floor(math.min(max_y, max_x * 9 / 16))
        local x = math.floor(y * 16 / 9)
        hl.dispatch(hl.dsp.window.resize({ x = x, y = y, window = w }))
        hl.dispatch(hl.dsp.window.center({ window = w }))
    end
end)
hl.bind(mainMod .. " + F",            hl.dsp.window.fullscreen())

hl.bind("ALT + TAB",                  hl.dsp.exec_cmd("noctalia msg window-switcher"))

hl.bind(mainMod .. " + K",            hl.dsp.exec_cmd([[noctalia msg notification-show "$(date '+%H:%M %A')"]]))
hl.bind(mainMod .. " + T",            hl.dsp.exec_cmd("noctalia msg panel-toggle control-center notifications"))

hl.bind(mainMod .. " + D",            hl.dsp.exec_cmd(menu))
hl.bind(mainMod .. " + P",            hl.dsp.window.pseudo())
hl.bind(mainMod .. " + E",            hl.dsp.layout("togglesplit"))
hl.bind(mainMod .. " + C", function()
    local ratio = hl.get_config("layout:single_window_aspect_ratio")
    local enabled = ratio and ratio[2] ~= 0

    hl.config({
        layout = {
            single_window_aspect_ratio = enabled and { 0, 0 } or { 16, 9 },
        },
    })
end)

hl.bind(mainMod .. " + R",            hl.dsp.exec_cmd("/home/daniel/go/bin/hyprtabs"))

hl.bind(mainMod .. " + L",            hl.dsp.exec_cmd("/home/daniel/.dotfiles/bin/lock"))
hl.bind(mainMod .. " + O",            hl.dsp.exec_cmd("/home/daniel/.dotfiles/bin/noctalia-ykman"))
hl.bind("SUPER + SHIFT + V",          hl.dsp.exec_cmd("noctalia msg panel-toggle clipboard"))
hl.bind("Print",                       hl.dsp.exec_cmd("sh -c 'flameshot gui --clipboard'"))
hl.bind(mainMod .. " + Y",            hl.dsp.window.pin())

-- Clamshell mode
hl.bind(mainMod .. " + code:108",     hl.dsp.exec_cmd("/home/daniel/.dotfiles/bin/clamshell"))
hl.bind(mainMod .. " + code:34",      hl.dsp.exec_cmd("/home/daniel/.dotfiles/bin/clamshell"))

-- Lid switch
hl.bind("switch:off:Lid Switch", hl.dsp.exec_cmd("/home/daniel/.dotfiles/bin/clamshell off"), { locked = true })
hl.bind("switch:on:Lid Switch",  hl.dsp.exec_cmd("/home/daniel/.dotfiles/bin/clamshell on"), { locked = true })

-- Move focus with arrow keys
hl.bind(mainMod .. " + left",  hl.dsp.focus({ direction = "left" }))
hl.bind(mainMod .. " + right", hl.dsp.focus({ direction = "right" }))
hl.bind(mainMod .. " + up",    hl.dsp.focus({ direction = "up" }))
hl.bind(mainMod .. " + down",  hl.dsp.focus({ direction = "down" }))

-- Keep every numbered bar workspace visible even while empty.
for i = 1, 9 do
    hl.workspace_rule({ workspace = tostring(i), persistent = true })
end

-- Switch workspaces with mainMod + [0-9]
-- Move active window to a workspace with mainMod + SHIFT + [0-9]
for i = 1, 10 do
    local key = i % 10
    hl.bind(mainMod .. " + " .. key,           hl.dsp.focus({ workspace = i }))
    hl.bind(mainMod .. " + SHIFT + " .. key,   hl.dsp.window.move({ workspace = i }))
end

-- Scroll through workspaces
hl.bind(mainMod .. " + mouse_down", hl.dsp.focus({ workspace = "e+1" }))
hl.bind(mainMod .. " + mouse_up",  hl.dsp.focus({ workspace = "e-1" }))

-- Cursor zoom with Ctrl+Super + scroll
-- Lua parser disables `hyprctl keyword`; set the option in-VM via `hyprctl eval` instead.
local zoomIn  = [[hyprctl -q eval 'local z = hl.get_config("cursor:zoom_factor") * 1.1 hl.config({ cursor = { zoom_factor = z } })']]
local zoomOut = [[hyprctl -q eval 'local z = hl.get_config("cursor:zoom_factor") * 0.9 if z < 1 then z = 1 end hl.config({ cursor = { zoom_factor = z } })']]
local zoomReset = [[hyprctl -q eval 'hl.config({ cursor = { zoom_factor = 1 } })']]

hl.bind("SUPER + CTRL + mouse_up",   hl.dsp.exec_cmd(zoomIn))
hl.bind("SUPER + CTRL + mouse_down", hl.dsp.exec_cmd(zoomOut))
hl.bind(mainMod .. " + HOME",      hl.dsp.exec_cmd(zoomReset))
hl.bind(mainMod .. " + minus",     hl.dsp.exec_cmd(zoomOut), { repeating = true })

-- Move/resize windows with mouse
hl.bind(mainMod .. " + mouse:272", hl.dsp.window.drag(),   { mouse = true })
hl.bind(mainMod .. " + mouse:273", hl.dsp.window.resize(), { mouse = true })

local ipc = "noctalia msg "

-- Volume and brightness (locked + repeating + description)
hl.bind("XF86AudioRaiseVolume",  hl.dsp.exec_cmd(ipc .. "volume-up"),       { locked = true, repeating = true, description = "Volume up" })
hl.bind("XF86AudioLowerVolume",  hl.dsp.exec_cmd(ipc .. "volume-down"),     { locked = true, repeating = true, description = "Volume down" })
hl.bind("XF86AudioMute",         hl.dsp.exec_cmd(ipc .. "volume-mute"),     { locked = true, repeating = true, description = "Mute" })
hl.bind("XF86AudioMicMute",      hl.dsp.exec_cmd(ipc .. "mic-mute"),        { locked = true, repeating = true, description = "Mute microphone" })
hl.bind("XF86MonBrightnessUp",   hl.dsp.exec_cmd(ipc .. "brightness-up"),   { locked = true, repeating = true, description = "Brightness up" })
hl.bind("XF86MonBrightnessDown", hl.dsp.exec_cmd(ipc .. "brightness-down"), { locked = true, repeating = true, description = "Brightness down" })

-- Precise 1% adjustments with Alt modifier
hl.bind("ALT + XF86AudioRaiseVolume",  hl.dsp.exec_cmd(ipc .. "volume-up 1%"),                { locked = true, repeating = true, description = "Volume up precise" })
hl.bind("ALT + XF86AudioLowerVolume",  hl.dsp.exec_cmd(ipc .. "volume-down 1%"),              { locked = true, repeating = true, description = "Volume down precise" })
hl.bind("ALT + XF86MonBrightnessUp",   hl.dsp.exec_cmd(ipc .. "brightness-up current 1%"),   { locked = true, repeating = true, description = "Brightness up precise" })
hl.bind("ALT + XF86MonBrightnessDown", hl.dsp.exec_cmd(ipc .. "brightness-down current 1%"), { locked = true, repeating = true, description = "Brightness down precise" })

-- Media keys (locked + description)
hl.bind("XF86AudioNext",  hl.dsp.exec_cmd(ipc .. "media next"),     { locked = true, description = "Next track" })
hl.bind("XF86AudioPause", hl.dsp.exec_cmd(ipc .. "media toggle"),   { locked = true, description = "Pause" })
hl.bind("XF86AudioPlay",  hl.dsp.exec_cmd(ipc .. "media toggle"),   { locked = true, description = "Play" })
hl.bind("XF86AudioPrev",  hl.dsp.exec_cmd(ipc .. "media previous"), { locked = true, description = "Previous track" })


-- bind = SUPER, g, hyprexpo:expo, toggle
-- bind = $mainMod, code:191, hyprexpo:expo, toggle
-- bind = , code:191, hyprexpo:expo, toggle
-- bindm = ALT, mouse:277, hyprexpo:expo toggle
-- bindel = , code:201, hyprexpo:expo, toggle
-- bindel = SUPER SHIFT, XF86Assistant, hyprexpo:expo, toggle
-- bind = , XF86Assistant, hyprexpo:expo, toggle
-- bindeld = ,XF86Assistant, Foo, hyprexpo:expo, toggle
-- bind = $mainMod, z, easymotion, action:hyprctl dispatch focuswindow address:{}
