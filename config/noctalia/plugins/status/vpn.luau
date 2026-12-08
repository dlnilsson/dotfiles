require("./status-widget.luau")("vpn", nil, function()
    local vpn = noctalia.state.get("vpn")
    if vpn and vpn.class == "appgate" then
        noctalia.runAsync({ "sh", "-c",
            [[umbriel msg window-focus "$(umbriel windows --json | jq -r 'first(.[] | select(.title=="Appgate SDP") | .id)')"]] },
            function() end)
    end
end)

function onRightClick()
    noctalia.togglePanel("dln/status:tailscale-services")
end
