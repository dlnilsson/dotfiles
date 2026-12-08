local output = barWidget.outputName()
-- Only the Umbriel feed reports per-output occupancy.
local umbriel = false

local function switchWorkspace(workspace)
    local command
    if not umbriel then
        command = {
            "hyprctl", "dispatch",
            'hl.dsp.focus({ workspace = "' .. tostring(workspace) .. '" })',
        }
    elseif workspace == "e+1" then
        command = { "umbriel", "msg", "workspace-next" }
    elseif workspace == "e-1" then
        command = { "umbriel", "msg", "workspace-previous" }
    else
        command = { "umbriel", "msg", "workspace-switch", tostring(workspace), "--output", output }
    end
    noctalia.runAsync(command, function(result)
        if result.exitCode ~= 0 then
            noctalia.log("Workspace switch failed: " .. result.stdout .. result.stderr)
        end
    end)
end

local function render(state)
    local active = state and state.active[output]
    umbriel = state ~= nil and state.occupied_by_output ~= nil
    local occupied = {}
    local ids = state and (umbriel and state.occupied_by_output[output] or state.occupied) or {}
    for _, id in ipairs(ids) do
        occupied[id] = true
    end

    local children = {}
    for id = 1, 9 do
        local selected = id == active
        table.insert(children, ui.column({
            key = tostring(id),
            width = 26,
            height = 23,
            align = "center",
            justify = "space_between",
            tooltip = "Switch to workspace " .. tostring(id),
            onClick = function()
                switchWorkspace(id)
            end,
        }, {
            ui.box({ width = 26, height = 3, fill = "#00000000" }),
            ui.label({
                text = tostring(id),
                color = (selected or occupied[id]) and "#d8dee9" or "#4c566a",
            }),
            ui.box({ width = 26, height = 3, fill = selected and "#d08770" or "#00000000" }),
        }))
    end
    barWidget.render(ui.row({ gap = 0, align = "center" }, children))
end

noctalia.state.watch("workspaces", render)
render(noctalia.state.get("workspaces"))

function onScroll(axis, steps)
    if axis == "vertical" and steps ~= 0 then
        switchWorkspace(steps > 0 and "e+1" or "e-1")
    end
end
