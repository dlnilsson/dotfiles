require("./status-widget.luau")("gh", nil, function()
    noctalia.runAsync({ "kitty", "-e", "gh", "notify" }, function() end)
end)
