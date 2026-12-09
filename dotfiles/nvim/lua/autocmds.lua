require("nvchad.autocmds")

vim.api.nvim_create_autocmd("VimEnter", {
  callback = function()
    if vim.o.diff or vim.list_contains({ "gitcommit", "gitrebase" }, vim.bo.filetype) then
      return
    end

    vim.cmd("NvimTreeFocus")
    if vim.fn.argc() > 0 then
      vim.cmd("wincmd p")
    end
  end,
  desc = "Open nvim-tree, keeping focus on the opened file",
})
