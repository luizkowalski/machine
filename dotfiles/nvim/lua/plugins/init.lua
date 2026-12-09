return {
  {
    "echasnovski/mini.trailspace",
    event = "User FilePost",
    opts = {},
  },
  {
    "sindrets/diffview.nvim",
    cmd = { "DiffviewOpen", "DiffviewFileHistory" },
  },
  {
    "petertriho/nvim-scrollbar",
    lazy = false,
    opts = {},
  },
  {
    "weizheheng/ror.nvim",
    ft = { "ruby", "eruby" },
    opts = {},
  },
  {
    "VonHeikemen/fine-cmdline.nvim",
    cmd = "FineCmdline",
    dependencies = { "MunifTanjim/nui.nvim" },
  },
  {
    "nvim-treesitter/nvim-treesitter",
    dependencies = { "nvim-treesitter/nvim-treesitter-context" },
    opts = {
      ensure_installed = {
        "bash",
        "c",
        "css",
        "dockerfile",
        "embedded_template",
        "html",
        "javascript",
        "json",
        "latex",
        "lua",
        "luadoc",
        "markdown",
        "printf",
        "ruby",
        "sql",
        "terraform",
        "toml",
        "typescript",
        "vim",
        "vimdoc",
        "yaml",
      },
    },
  },
  {
    "kdheepak/lazygit.nvim",
    cmd = "LazyGit",
    dependencies = { "nvim-lua/plenary.nvim" },
  },
  {
    "github/copilot.vim",
    lazy = false,
  },
  {
    "hrsh7th/nvim-cmp",
    opts = function(_, opts)
      opts.completion.autocomplete = false
      return opts
    end,
  },
  {
    "stevearc/conform.nvim",
    event = "BufWritePre",
    cmd = "ConformInfo",
    opts = {
      formatters_by_ft = {
        yaml = { "yamlfmt" },
        javascript = { "standardjs" },
        javascriptreact = { "standardjs" },
      },
      format_on_save = {
        timeout_ms = 500,
        lsp_format = "fallback",
      },
    },
  },
  {
    "mfussenegger/nvim-lint",
    event = { "BufReadPre", "BufNewFile" },
    config = function()
      local lint = require("lint")
      lint.linters_by_ft = {
        dockerfile = { "hadolint" },
        javascript = { "standardjs" },
        javascriptreact = { "standardjs" },
      }
      vim.api.nvim_create_autocmd({ "BufEnter", "BufWritePost", "InsertLeave" }, {
        group = vim.api.nvim_create_augroup("Lint", { clear = true }),
        callback = function()
          lint.try_lint()
        end,
      })
    end,
  },
  {
    "lewis6991/gitsigns.nvim",
    opts = {
      current_line_blame = true,
      current_line_blame_opts = { delay = 150 },
      current_line_blame_formatter = "<author>, <author_time:%d-%b-%Y> - <summary>",
    },
  },
  {
    "mason-org/mason-lspconfig.nvim",
    dependencies = { "mason-org/mason.nvim" },
    lazy = false,
    opts = {
      ensure_installed = {
        "bashls",
        "cssls",
        "docker_compose_language_service",
        "dockerls",
        "html",
        "jsonls",
        "lua_ls",
        "taplo",
        "terraformls",
        "texlab",
        "yamlls",
      },
    },
  },
  {
    "neovim/nvim-lspconfig",
    config = function()
      require("configs.lspconfig")
    end,
  },
  {
    "lukas-reineke/indent-blankline.nvim",
    opts = {
      scope = { enabled = false },
    },
  },
  {
    "echasnovski/mini.indentscope",
    event = "User FilePost",
    opts = {
      draw = { delay = 50 },
    },
  },
  {
    "echasnovski/mini.cursorword",
    event = "User FilePost",
    opts = {},
  },
  {
    "rgroli/other.nvim",
    cmd = { "Other", "OtherSplit", "OtherVSplit", "OtherTabNew" },
    main = "other-nvim",
    opts = {
      mappings = { "rails" },
      rememberBuffers = false,
    },
  },
  {
    "nvim-telescope/telescope.nvim",
    opts = {
      defaults = {
        file_ignore_patterns = { "node_modules", "sorbet" },
      },
    },
  },
  {
    "numToStr/Comment.nvim",
    lazy = false,
    opts = {},
  },
}
