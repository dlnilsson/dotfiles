-- Run from any directory: lua config/noctalia/plugins/status/test.lua
local root = arg[0]:match("^(.*)/[^/]+$") or "."
local plugin = root .. "/"
local now, calls, streamCallback, streams = 0, {}, nil, 0
local state, watchers, files = {}, {}, {}
local decoded = {
    usage = { text = "18.8M", tooltip = "OpenAI: 18.8M" },
    waiting = { text = "Codex: 1", tooltip = "Action required", class = "action-required" },
    idle = { text = "", tooltip = "No action required", class = "idle" },
    malformed = { text = 123 },
    tailscale = { text = "tailscale", tooltip = "Tailscale: test tailnet", class = "tailscale" },
    appgate = { text = "appgate", tooltip = "Appgate SDP running", class = "appgate" },
    disconnected = { text = "off", tooltip = "No VPN active", class = "disconnected" },
    reviews = { text = "\u{f296} 2", tooltip = "group/project!1  Fix", class = "pending" },
    noreviews = { text = "", tooltip = "No open MRs awaiting review", class = "none" },
    prs = { text = "\u{f09b} 1", tooltip = "owner/repo#1  Fix", class = "pending" },
}
local host = {
    setUpdateInterval = function(ms) assert(ms == 1000) end,
    expandPath = function(path) return path end,
    getenv = function(name) return name == "XDG_RUNTIME_DIR" and "/run/user/test" or nil end,
    readFile = function(path) return files[path] end,
    runAsync = function(argv, callback)
        table.insert(calls, { argv = argv, callback = callback })
        return true
    end,
    runStream = function(command, callback)
        assert(command == "~/.dotfiles/noctalia-workspaces-zig/zig-out/bin/noctalia-workspaces")
        streams = streams + 1
        streamCallback = callback
        return true
    end,
    json = { decode = function(raw) return decoded[raw] end },
    state = {
        get = function(key) return state[key] end,
        set = function(key, value)
            state[key] = value
            for _, callback in ipairs(watchers[key] or {}) do callback(value) end
        end,
        watch = function(key, callback)
            watchers[key] = watchers[key] or {}
            table.insert(watchers[key], callback)
        end,
    },
}

local function loadEntry(name, widget)
    local env = setmetatable({
        noctalia = host,
        os = { time = function() return now end },
        barWidget = widget,
        ui = {},
    }, { __index = _G })
    for _, kind in ipairs({ "row", "column", "box", "label", "glyph" }) do
        env.ui[kind] = function(props, children)
            return { kind = kind, props = props, children = children }
        end
    end
    env.require = function(path)
        assert(path:match("^%./.*%.luau$"), "Noctalia requires an explicit relative module path")
        return assert(loadfile(plugin .. path, "t", env))()
    end
    assert(loadfile(plugin .. name, "t", env))()
    return env
end

local function widget(name, output)
    local view = {}
    local initializing = true
    local env = loadEntry(name .. ".luau", {
        setVisible = function(value) view.visible = value end,
        render = function(tree) view.tree = tree end,
        setTooltip = function(value) view.tooltip = value end,
        outputName = function() return initializing and (output or "DP-2") or nil end,
    })
    initializing = false
    view.update = env.update
    return view
end

local function complete(index, raw, code)
    calls[index].callback({ exitCode = code or 0, stdout = raw })
end

local service = loadEntry("service.luau")
local usage, codex, claude = widget("ef-usage"), widget("codex"), widget("claude")
local vpn, glab, gh = widget("vpn"), widget("glab"), widget("gh")
local secondMonitor = widget("codex")
assert(not usage.visible and not codex.visible and not claude.visible and not glab.visible and not gh.visible)

service.update()
assert(#calls == 6)
assert(calls[1].argv[1] == "~/.dotfiles/bin/waybar-ef-usage")
assert(calls[2].argv[1] == "~/.dotfiles/bin/codex-status")
assert(calls[3].argv[1] == "~/.dotfiles/bin/claude-status")
assert(calls[4].argv[1] == "~/.dotfiles/bin/vpn-status")
assert(calls[5].argv[1] == "~/.dotfiles/bin/glab-my-reviews")
assert(calls[6].argv[1] == "~/.dotfiles/bin/gh-my-reviews")
now = 10
service.update()
assert(#calls == 6, "polls must not overlap while a script is running")
complete(1, "usage")
complete(2, "waiting")
complete(3, "idle")
complete(4, "tailscale")
complete(5, "reviews")
complete(6, "prs")
assert(glab.visible and glab.tree.children[1].props.text == "\u{f296} 2")
assert(glab.tree.children[1].props.color == "#d08770")
assert(glab.tooltip == "group/project!1  Fix")
glab.tree.props.onClick()
assert(calls[#calls].argv[1] == "xdg-open")
table.remove(calls)
assert(gh.visible and gh.tree.children[1].props.text == "\u{f09b} 1")
assert(gh.tooltip == "owner/repo#1  Fix")
gh.tree.props.onClick()
assert(calls[#calls].argv[1] == "~/.local/bin/kitty" and calls[#calls].argv[4] == "--hold" and calls[#calls].argv[6] == "notify")
table.remove(calls)
assert(usage.visible and usage.tree.children[2].props.text == "18.8M")
assert(usage.tooltip == "OpenAI: 18.8M")
assert(codex.visible and secondMonitor.visible)
assert(codex.tree.props.fill == "#ebcb8b")
assert(codex.tree.children[1].props.color == "#2e3440")
assert(codex.tree.children[1].props.fontWeight == "bold")
assert(not claude.visible)
assert(vpn.visible and vpn.tree.children[1].props.text == "tailscale")
assert(vpn.tree.children[1].props.color == "#88c0d0")
assert(vpn.tooltip == "Tailscale: test tailnet")

now = 20
service.update()
assert(#calls == 9, "agent and VPN polling must not rerun the 60-second usage poll")
complete(7, "idle")
complete(8, "waiting")
complete(9, "appgate")
assert(not codex.visible and not secondMonitor.visible)
assert(claude.visible and claude.tree.props.fill == "#ebcb8b")
assert(vpn.tree.children[1].props.color == "#b48ead")
vpn.tree.props.onClick()
assert(calls[#calls].argv[3]:find("window%-focus"), "clicking appgate must focus its window")
table.remove(calls)

now = 30
service.update()
assert(#calls == 11, "VPN must wait for its 15-second interval")
complete(10, "idle")
complete(11, "idle")
now = 35
service.update()
assert(#calls == 12 and calls[12].argv[1] == "~/.dotfiles/bin/vpn-status")
complete(12, "disconnected")
assert(vpn.visible and vpn.tree.children[1].props.text == "off")
assert(vpn.tree.children[1].props.color == "#4c566a")

now = 60
service.update()
assert(#calls == 16)
complete(13, "malformed")
complete(14, "invalid JSON")
complete(15, "", 1)
complete(16, "", 1)
assert(usage.visible and usage.tree.children[2].props.text == "?")
assert(usage.tooltip:find("unavailable"))
assert(not codex.visible and not claude.visible)
assert(vpn.visible and vpn.tree.children[1].props.text == "?")

now = 120
service.update()
complete(17, "usage")
complete(18, "waiting")
complete(19, "idle")
complete(20, "tailscale")
assert(calls[21].argv[1] == "~/.dotfiles/bin/glab-my-reviews", "GitLab must wait for its 120-second interval")
complete(21, "noreviews")
assert(calls[22].argv[1] == "~/.dotfiles/bin/gh-my-reviews", "GitHub must wait for its 120-second interval")
complete(22, "noreviews")
assert(not gh.visible, "GitHub must hide when there are no reviews")
assert(usage.tree.children[2].props.text == "18.8M" and codex.visible)
assert(not glab.visible, "GitLab must hide when there are no reviews")
print("PASS: shared polls, intervals, agent styling, VPN states, GitLab/GitHub reviews, invalid output, and recovery")

files["/run/user/test/power_saver_state"] = "powersave\n"
now = 130
service.update()
assert(#calls == 22, "power saver must stretch every poll interval")
now = 180
service.update()
assert(#calls == 24 and calls[23].argv[1] == "~/.dotfiles/bin/codex-status"
    and calls[24].argv[1] == "~/.dotfiles/bin/claude-status", "agent polls must run every 60 seconds in power saver")
complete(23, "idle")
complete(24, "idle")
files["/run/user/test/power_saver_state"] = "performance\n"
now = 181
service.update()
assert(#calls == 26 and calls[25].argv[1] == "~/.dotfiles/bin/waybar-ef-usage"
    and calls[26].argv[1] == "~/.dotfiles/bin/vpn-status", "leaving power saver must restore the normal intervals")
complete(25, "usage")
complete(26, "tailscale")
print("PASS: power saver stretches status polls and leaving it restores them")

local feed = loadEntry("workspace-service.luau")
local workspaces, laptop = widget("workspaces"), widget("workspaces", "eDP-1")
local window, laptopWindow = widget("active-window"), widget("active-window", "eDP-1")
assert(not window.visible and not laptopWindow.visible)
feed.update()
feed.update()
assert(streams == 1, "there must be one event subscription for every monitor")
decoded.workspaces = {
    active = { ["DP-2"] = 6, ["eDP-1"] = 2 }, occupied = { 1, 2, 6 },
    titles = {
        ["DP-2"] = { text = " Example", tooltip = "Example — Zen Browser" },
        ["eDP-1"] = { text = " general", tooltip = "general - Slack" },
    },
}
streamCallback("workspaces")
assert(#workspaces.tree.children == 9 and #laptop.tree.children == 9)
for id, node in ipairs(workspaces.tree.children) do
    assert(node.children[2].props.text == tostring(id))
    local underline = node.children[3].props
    assert(underline.height == 3)
    assert(underline.fill == (id == 6 and "#d08770" or "#00000000"))
    assert(node.props.fill == nil, "workspace labels must not have a filled background")
end
assert(laptop.tree.children[2].children[3].props.fill == "#d08770")
    for id = 1, 9 do
    workspaces.tree.children[id].props.onClick()
    local argv = calls[#calls].argv
    assert(argv[1] == "hyprctl" and argv[2] == "dispatch")
    assert(argv[3] == 'hl.dsp.focus({ workspace = "' .. id .. '" })',
        "click must activate the chosen workspace using Hyprland's Lua API")
end
decoded.workspaces.active["DP-2"] = 9
streamCallback("workspaces")
assert(workspaces.tree.children[6].children[3].props.fill == "#00000000")
assert(workspaces.tree.children[9].children[3].props.fill == "#d08770")
print("PASS: all nine labels, monitor-local active underline, event updates, and workspace clicks")
assert(window.visible and window.tree.props.text == " Example")
assert(window.tree.props.maxWidth == 400 and window.tree.props.maxLines == 1)
assert(window.tooltip == "Example — Zen Browser")
assert(laptopWindow.visible and laptopWindow.tree.props.text == " general")
decoded.workspaces.titles["DP-2"] = { text = "New title", tooltip = "New title" }
streamCallback("workspaces")
assert(window.tree.props.text == "New title")
assert(laptopWindow.tree.props.text == " general")
decoded.workspaces.titles = {}
streamCallback("workspaces")
assert(not window.visible and window.tooltip == "" and not laptopWindow.visible)
print("PASS: monitor-local window titles, original tooltips, title changes, and empty workspaces")
