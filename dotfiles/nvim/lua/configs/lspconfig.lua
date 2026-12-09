require("nvchad.configs.lspconfig").defaults()

vim.lsp.config("ruby_lsp", {
  init_options = { linters = { "rubocop" } },
})

vim.lsp.config("tailwindcss", {
  cmd = { "./node_modules/.bin/tailwindcss-language-server", "--stdio" },
  filetypes = { "html", "css", "scss", "erb", "eruby", "postcss" },
})

vim.lsp.enable({ "ruby_lsp", "tailwindcss", "typos_lsp" })
