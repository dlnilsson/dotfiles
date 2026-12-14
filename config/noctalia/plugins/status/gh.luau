require("./status-widget.luau")("gh", nil, function()
    -- noctalia's PATH lacks ~/.local/bin; --hold keeps a shell open after gh notify exits.
    noctalia.runAsync({ noctalia.expandPath("~/.local/bin/kitty"), "--class", "gh-notify", "--hold", "gh", "notify" },
        function() end)
end)
